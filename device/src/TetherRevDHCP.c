#include <arpa/inet.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <time.h>

enum {
    HEADER_SIZE = 236,
    OPTIONS_START = 240,
    MIN_REPLY_SIZE = 300,
    DATAGRAM_SIZE = 1500,
    ETH_HEADER_SIZE = 14,
    IPV4_MIN_HEADER_SIZE = 20,
    UDP_HEADER_SIZE = 8,
    MAX_FRAME_SIZE = ETH_HEADER_SIZE + IPV4_MIN_HEADER_SIZE + UDP_HEADER_SIZE + DATAGRAM_SIZE,
    XID_OFFSET = 4,
    FLAGS_OFFSET = 10,
    CIADDR_OFFSET = 12,
    YIADDR_OFFSET = 16,
    GIADDR_OFFSET = 24,
    CHADDR_OFFSET = 28,
    MAC_SIZE = 6,

    // Darwin XNU bsd/net/bpf.h SIZEOF_BPF_HDR is 18 (8B tv + 4B caplen + 4B datalen + 2B hdrlen).
    // On ARMv7, sizeof(struct bpf_hdr) is padded to 20, whereas the kernel sets bh_hdrlen = 18
    // for DLT_EN10MB so 18 + 14 (Ethernet) = 32 aligns the IPv4 header.
    BPF_HDR_MIN_SIZE = 18,
    BPF_ALIGN = 4,

    OPT_PAD = 0,
    OPT_MASK = 1,
    OPT_BROADCAST = 28,
    OPT_REQUESTED_IP = 50,
    OPT_LEASE_TIME = 51,
    OPT_MESSAGE_TYPE = 53,
    OPT_SERVER_ID = 54,
    OPT_CLIENT_ID = 61,
    OPT_END = 255,

    DISCOVER = 1,
    OFFER = 2,
    REQUEST = 3,
    DECLINE = 4,
    ACK = 5,
    NAK = 6,
    RELEASE = 7,
    INFORM = 8,

    OFFER_SECONDS = 15,
    LEASE_SECONDS = 120,
    DECLINE_SECONDS = 60,
    DHCP_SERVER_PORT = 67,
    DHCP_CLIENT_PORT = 68,
};

static const uint32_t DeviceAddress = 0xac140a02;
static const uint32_t LeaseAddress = 0xac140a03;
static const uint32_t SubnetMask = 0xffffff00;
static const uint32_t SubnetBroadcast = 0xac140aff;
static const uint8_t BroadcastMac[MAC_SIZE] = {0xff, 0xff, 0xff, 0xff, 0xff, 0xff};

typedef struct {
    uint8_t length;
    uint8_t bytes[255];
} ClientID;

typedef struct {
    uint8_t type;
    bool hasServer;
    bool hasRequested;
    uint32_t server;
    uint32_t requested;
    uint32_t configuredAddress;
    ClientID client;
} Request;

typedef enum { FREE, OFFERED, ASSIGNED, DECLINED } LeaseState;

typedef struct {
    time_t expires;
    LeaseState state;
    ClientID owner;
} Lease;

typedef struct {
    uint8_t data[DATAGRAM_SIZE];
    size_t size;
    uint32_t destination;
    uint8_t destinationMac[MAC_SIZE];
    bool broadcast;
} Reply;

static uint16_t getUint16(const uint8_t *data) {
    return (uint16_t)(((uint16_t)data[0] << 8) | data[1]);
}

static void putUint16(uint8_t *data, uint16_t value) {
    data[0] = (uint8_t)(value >> 8);
    data[1] = (uint8_t)(value & 0xff);
}

static uint32_t getAddress(const uint8_t *data) {
    uint32_t value;
    memcpy(&value, data, sizeof(value));
    return ntohl(value);
}

static void putAddress(uint8_t *data, uint32_t value) {
    value = htonl(value);
    memcpy(data, &value, sizeof(value));
}

static uint32_t checksumAccumulate(uint32_t sum, const uint8_t *data, size_t size) {
    size_t i = 0;
    while (i + 1 < size) {
        sum += getUint16(data + i);
        i += 2;
    }
    if (i < size) {
        sum += (uint32_t)data[i] << 8;
    }
    return sum;
}

static uint16_t checksumFinish(uint32_t sum) {
    while (sum >> 16) {
        sum = (sum & 0xffffu) + (sum >> 16);
    }
    return (uint16_t)(~sum & 0xffffu);
}

static bool parseRequest(const uint8_t *data, size_t size, Request *request) {
    if (size <= OPTIONS_START || data[0] != 1 || data[1] != 1 || data[2] != MAC_SIZE ||
        data[CHADDR_OFFSET] & 1 || getAddress(data + GIADDR_OFFSET) ||
        getAddress(data + HEADER_SIZE) != 0x63825363) {
        return false;
    }

    *request = (Request){0};
    request->configuredAddress = getAddress(data + CIADDR_OFFSET);
    for (size_t i = OPTIONS_START; i < size;) {
        uint8_t code = data[i++];
        if (code == OPT_END) {
            return request->type != 0;
        }
        if (code == OPT_PAD) {
            continue;
        }
        if (i == size || (size_t)data[i] + 1 > size - i) {
            return false;
        }
        uint8_t length = data[i++];
        const uint8_t *option = data + i;
        i += length;
        switch (code) {
            case OPT_MESSAGE_TYPE:
                if (length != 1 || request->type || !option[0]) return false;
                request->type = option[0];
                break;
            case OPT_SERVER_ID:
                if (length != 4 || request->hasServer) return false;
                request->hasServer = true;
                request->server = getAddress(option);
                break;
            case OPT_REQUESTED_IP:
                if (length != 4 || request->hasRequested) return false;
                request->hasRequested = true;
                request->requested = getAddress(option);
                break;
            case OPT_CLIENT_ID:
                if (length < 2 || request->client.length) return false;
                request->client.length = length;
                memcpy(request->client.bytes, option, length);
                break;
        }
    }
    return false;
}

static void addOption(Reply *reply, uint8_t code, uint8_t size, const void *value) {
    reply->data[reply->size++] = code;
    reply->data[reply->size++] = size;
    memcpy(reply->data + reply->size, value, size);
    reply->size += size;
}

static void addIPOption(Reply *reply, uint8_t code, uint32_t address) {
    uint32_t value = htonl(address);
    addOption(reply, code, sizeof(value), &value);
}

static bool matches(const ClientID *a, const ClientID *b) {
    return a->length == b->length && memcmp(a->bytes, b->bytes, a->length) == 0;
}

static uint8_t handleRequest(const Request *request, const ClientID *client,
                             time_t now, Lease *lease) {
    if (lease->expires <= now) {
        lease->state = FREE;
    }
    if (request->hasServer && request->server != DeviceAddress) {
        if (request->type == REQUEST && lease->state == OFFERED && matches(client, &lease->owner)) {
            lease->state = FREE;
        }
        return 0;
    }

    bool owner = matches(client, &lease->owner);
    bool available = lease->state == FREE || (lease->state != DECLINED && owner);
    switch (request->type) {
        case DISCOVER:
            if (request->configuredAddress || request->hasServer || !available) return 0;
            if (lease->state != ASSIGNED) {
                *lease = (Lease){now + OFFER_SECONDS, OFFERED, *client};
            }
            return OFFER;
        case REQUEST: {
            if (request->configuredAddress ? request->hasRequested || request->hasServer
                                           : !request->hasRequested) return 0;
            uint32_t requested = request->configuredAddress
                               ? request->configuredAddress : request->requested;
            if (requested != LeaseAddress || !available) {
                return request->hasServer || !request->configuredAddress ? NAK : 0;
            }
            *lease = (Lease){now + LEASE_SECONDS, ASSIGNED, *client};
            return ACK;
        }
        case DECLINE:
            if (lease->state != FREE && owner && request->hasServer &&
                request->hasRequested && request->requested == LeaseAddress) {
                lease->state = DECLINED;
                lease->expires = now + DECLINE_SECONDS;
            }
            return 0;
        case RELEASE:
            if (lease->state == ASSIGNED && owner && request->hasServer &&
                request->configuredAddress == LeaseAddress) {
                lease->state = FREE;
            }
            return 0;
        case INFORM:
            return request->configuredAddress == LeaseAddress ? ACK : 0;
        default:
            return 0;
    }
}

static uint8_t buildReply(const uint8_t *input, size_t size, time_t now, Lease *lease, Reply *reply) {
    Request request;
    if (!parseRequest(input, size, &request)) {
        return 0;
    }
    ClientID client = request.client;
    if (!client.length) {
        client.length = MAC_SIZE + 1;
        client.bytes[0] = 1;
        memcpy(client.bytes + 1, input + CHADDR_OFFSET, MAC_SIZE);
    }
    uint8_t response = handleRequest(&request, &client, now, lease);
    if (!response) {
        return 0;
    }

    memset(reply->data, 0, sizeof(reply->data));
    reply->data[0] = 2;
    reply->data[1] = 1;
    reply->data[2] = MAC_SIZE;
    memcpy(reply->data + XID_OFFSET, input + XID_OFFSET, 4);
    memcpy(reply->data + FLAGS_OFFSET, input + FLAGS_OFFSET, 2);
    memcpy(reply->data + CHADDR_OFFSET, input + CHADDR_OFFSET, MAC_SIZE);
    putAddress(reply->data + HEADER_SIZE, 0x63825363);
    reply->size = OPTIONS_START;

    bool clientBroadcast = (input[FLAGS_OFFSET] & 0x80) != 0;
    if (response == NAK) {
        reply->broadcast = true;
        reply->destination = INADDR_BROADCAST;
        memcpy(reply->destinationMac, BroadcastMac, MAC_SIZE);
    } else {
        if (request.type != INFORM) {
            putAddress(reply->data + YIADDR_OFFSET, LeaseAddress);
        }
        if (request.configuredAddress) {
            putAddress(reply->data + CIADDR_OFFSET, request.configuredAddress);
            reply->broadcast = false;
            reply->destination = request.configuredAddress;
            memcpy(reply->destinationMac, input + CHADDR_OFFSET, MAC_SIZE);
        } else if (clientBroadcast) {
            reply->broadcast = true;
            reply->destination = INADDR_BROADCAST;
            memcpy(reply->destinationMac, BroadcastMac, MAC_SIZE);
        } else {
            reply->broadcast = false;
            reply->destination = LeaseAddress;
            memcpy(reply->destinationMac, input + CHADDR_OFFSET, MAC_SIZE);
        }
    }

    addOption(reply, OPT_MESSAGE_TYPE, sizeof(response), &response);
    addIPOption(reply, OPT_SERVER_ID, DeviceAddress);
    if (response != NAK) {
        if (request.type != INFORM) {
            addIPOption(reply, OPT_LEASE_TIME, LEASE_SECONDS);
        }
        addIPOption(reply, OPT_MASK, SubnetMask);
        addIPOption(reply, OPT_BROADCAST, SubnetBroadcast);
    }
    if (request.client.length) {
        addOption(reply, OPT_CLIENT_ID, request.client.length, request.client.bytes);
    }
    reply->data[reply->size++] = OPT_END;
    if (reply->size < MIN_REPLY_SIZE) {
        reply->size = MIN_REPLY_SIZE;
    }
    return response;
}

static bool parseEthernetDhcpFrame(const uint8_t *frame, size_t frameLen,
                                   const uint8_t localMac[MAC_SIZE],
                                   const uint8_t **dhcpOut, size_t *dhcpLenOut) {
    if (frameLen < ETH_HEADER_SIZE + IPV4_MIN_HEADER_SIZE + UDP_HEADER_SIZE) {
        return false;
    }
    if (getUint16(frame + 12) != 0x0800u) {
        return false;
    }
    if (localMac && memcmp(frame + MAC_SIZE, localMac, MAC_SIZE) == 0) {
        return false;
    }

    const uint8_t *ip = frame + ETH_HEADER_SIZE;
    if ((ip[0] >> 4) != 4) {
        return false;
    }
    size_t ihl = (size_t)(ip[0] & 0x0fu) * 4u;
    if (ihl < IPV4_MIN_HEADER_SIZE || ETH_HEADER_SIZE + ihl + UDP_HEADER_SIZE > frameLen) {
        return false;
    }
    size_t ipTotalLen = getUint16(ip + 2);
    if (ipTotalLen < ihl + UDP_HEADER_SIZE || ETH_HEADER_SIZE + ipTotalLen > frameLen) {
        return false;
    }
    if (ip[9] != IPPROTO_UDP || (getUint16(ip + 6) & 0x3fffu) != 0) {
        return false;
    }
    uint32_t dstIp = getAddress(ip + 16);
    if (dstIp != INADDR_BROADCAST && dstIp != SubnetBroadcast && dstIp != DeviceAddress) {
        return false;
    }

    const uint8_t *udp = ip + ihl;
    uint16_t srcPort = getUint16(udp);
    uint16_t dstPort = getUint16(udp + 2);
    size_t udpLen = getUint16(udp + 4);
    if (srcPort != DHCP_CLIENT_PORT || dstPort != DHCP_SERVER_PORT) {
        return false;
    }
    if (udpLen < UDP_HEADER_SIZE || ihl + udpLen > ipTotalLen) {
        return false;
    }

    *dhcpOut = udp + UDP_HEADER_SIZE;
    *dhcpLenOut = udpLen - UDP_HEADER_SIZE;
    return true;
}

static size_t buildEthernetDhcpFrame(uint8_t *frame, size_t capacity,
                                     const uint8_t srcMac[MAC_SIZE], uint16_t ipId,
                                     const Reply *reply) {
    size_t udpLen = UDP_HEADER_SIZE + reply->size;
    size_t ipLen = IPV4_MIN_HEADER_SIZE + udpLen;
    size_t totalLen = ETH_HEADER_SIZE + ipLen;
    if (totalLen > capacity || ipLen > 0xffffu) {
        return 0;
    }

    memset(frame, 0, ETH_HEADER_SIZE + IPV4_MIN_HEADER_SIZE + UDP_HEADER_SIZE);
    memcpy(frame, reply->destinationMac, MAC_SIZE);
    memcpy(frame + MAC_SIZE, srcMac, MAC_SIZE);
    putUint16(frame + 12, 0x0800u);

    uint8_t *ip = frame + ETH_HEADER_SIZE;
    ip[0] = 0x45;
    ip[1] = 0x10;
    putUint16(ip + 2, (uint16_t)ipLen);
    putUint16(ip + 4, ipId);
    putUint16(ip + 6, 0);
    ip[8] = 64;
    ip[9] = IPPROTO_UDP;
    putAddress(ip + 12, DeviceAddress);
    putAddress(ip + 16, reply->destination);
    putUint16(ip + 10, checksumFinish(checksumAccumulate(0, ip, IPV4_MIN_HEADER_SIZE)));

    uint8_t *udp = ip + IPV4_MIN_HEADER_SIZE;
    putUint16(udp, DHCP_SERVER_PORT);
    putUint16(udp + 2, DHCP_CLIENT_PORT);
    putUint16(udp + 4, (uint16_t)udpLen);
    memcpy(udp + UDP_HEADER_SIZE, reply->data, reply->size);

    uint8_t pseudo[12];
    putAddress(pseudo, DeviceAddress);
    putAddress(pseudo + 4, reply->destination);
    pseudo[8] = 0;
    pseudo[9] = IPPROTO_UDP;
    putUint16(pseudo + 10, (uint16_t)udpLen);
    uint32_t udpSum = checksumAccumulate(0, pseudo, sizeof(pseudo));
    udpSum = checksumAccumulate(udpSum, udp, udpLen);
    uint16_t udpCheck = checksumFinish(udpSum);
    putUint16(udp + 6, udpCheck ? udpCheck : 0xffffu);

    return totalLen;
}

static size_t bpfWordAlign(size_t value) {
    return (value + (BPF_ALIGN - 1u)) & ~(size_t)(BPF_ALIGN - 1u);
}

typedef void (*BpfFrameHandler)(const uint8_t *frame, size_t frameLen, void *ctx);

static size_t parseBpfBuffer(const uint8_t *buffer, size_t length,
                             BpfFrameHandler handler, void *ctx) {
    size_t offset = 0;
    size_t count = 0;
    while (offset + BPF_HDR_MIN_SIZE <= length) {
        uint32_t caplen = 0;
        uint16_t hdrlen = 0;
        memcpy(&caplen, buffer + offset + 8, sizeof(caplen));
        memcpy(&hdrlen, buffer + offset + 16, sizeof(hdrlen));
        if (hdrlen < BPF_HDR_MIN_SIZE ||
            (size_t)hdrlen > length - offset ||
            (size_t)caplen > length - offset - (size_t)hdrlen) {
            break;
        }
        handler(buffer + offset + hdrlen, caplen, ctx);
        count++;
        size_t step = bpfWordAlign((size_t)hdrlen + (size_t)caplen);
        if (!step || step > length - offset) {
            break;
        }
        offset += step;
    }
    return count;
}

#ifndef TETHERREV_DHCP_TEST

#include <CoreFoundation/CoreFoundation.h>
#include <errno.h>
#include <fcntl.h>
#include <ifaddrs.h>
#include <net/if.h>
#include <net/if_dl.h>
#include <netinet/in.h>
#include <notify.h>
#include <poll.h>
#include <stdlib.h>
#include <sys/ioccom.h>
#include <sys/ioctl.h>
#include <sys/socket.h>
#include <sys/time.h>
#include <syslog.h>
#include <unistd.h>

// Darwin XNU bsd/net/bpf.h ABI definitions for iOS ARMv7.
#define TETHERREV_DLT_EN10MB 1u

struct tetherrev_bpf_insn {
    uint16_t code;
    uint8_t jt;
    uint8_t jf;
    uint32_t k;
};

struct tetherrev_bpf_program {
    unsigned int bf_len;
    struct tetherrev_bpf_insn *bf_insns;
};

#define TETHERREV_BIOCGBLEN     _IOR('B', 102, unsigned int)
#define TETHERREV_BIOCSETF      _IOW('B', 103, struct tetherrev_bpf_program)
#define TETHERREV_BIOCGDLT      _IOR('B', 106, unsigned int)
#define TETHERREV_BIOCSETIF     _IOW('B', 108, struct ifreq)
#define TETHERREV_BIOCSRTIMEOUT _IOW('B', 109, struct timeval)
#define TETHERREV_BIOCIMMEDIATE _IOW('B', 112, unsigned int)
#define TETHERREV_BIOCSHDRCMPLT _IOW('B', 117, unsigned int)
#define TETHERREV_BIOCSSEESENT  _IOW('B', 119, unsigned int)

static bool preferenceEnabled(CFDictionaryRef prefs, CFStringRef key) {
    CFTypeRef value = prefs ? CFDictionaryGetValue(prefs, key) : NULL;
    return value && CFGetTypeID(value) == CFBooleanGetTypeID() && CFBooleanGetValue(value);
}

static int printPreferences(void) {
    CFPropertyListRef plist = NULL;
    const char path[] = "/var/mobile/Library/Preferences/net.tetherrev.tetherrev.plist";
    CFURLRef url = CFURLCreateFromFileSystemRepresentation(NULL, (const UInt8 *)path, sizeof(path) - 1, false);
    CFReadStreamRef stream = url ? CFReadStreamCreateWithFile(NULL, url) : NULL;
    if (stream && CFReadStreamOpen(stream)) {
        plist = CFPropertyListCreateWithStream(NULL, stream, 0, kCFPropertyListImmutable, NULL, NULL);
        CFReadStreamClose(stream);
    }
    if (stream) CFRelease(stream);
    if (url) CFRelease(url);

    CFDictionaryRef prefs = plist && CFGetTypeID(plist) == CFDictionaryGetTypeID() ? plist : NULL;
    CFTypeRef selection = prefs ? CFDictionaryGetValue(prefs, CFSTR("Interface")) : NULL;
    char interface[IF_NAMESIZE] = "auto";
    if (selection && CFGetTypeID(selection) == CFStringGetTypeID()) {
        char name[IF_NAMESIZE];
        if (CFStringGetCString(selection, name, sizeof(name), kCFStringEncodingASCII) &&
            name[0] && strspn(name, "abcdefghijklmnopqrstuvwxyz0123456789") == strlen(name)) {
            strcpy(interface, name);
        }
    }
    printf("%d %d %d %s\n", preferenceEnabled(prefs, CFSTR("Enabled")),
           preferenceEnabled(prefs, CFSTR("WAN")),
           preferenceEnabled(prefs, CFSTR("Proxy")), interface);
    if (plist) CFRelease(plist);
    return EXIT_SUCCESS;
}

static int probeTcp(const char *host, const char *portText) {
    struct in_addr address;
    if (inet_pton(AF_INET, host, &address) != 1) {
        return EXIT_FAILURE;
    }
    char *end = NULL;
    long port = strtol(portText, &end, 10);
    if (!end || *end != '\0' || port <= 0 || port > 65535) {
        return EXIT_FAILURE;
    }
    int fd = socket(AF_INET, SOCK_STREAM, 0);
    if (fd < 0) {
        return EXIT_FAILURE;
    }
    int flags = fcntl(fd, F_GETFL, 0);
    if (flags < 0 || fcntl(fd, F_SETFL, flags | O_NONBLOCK) < 0) {
        close(fd);
        return EXIT_FAILURE;
    }
    struct sockaddr_in target = {
        .sin_len = sizeof(target),
        .sin_family = AF_INET,
        .sin_port = htons((uint16_t)port),
        .sin_addr = address,
    };
    int rc = connect(fd, (struct sockaddr *)&target, sizeof(target));
    if (rc == 0) {
        close(fd);
        return EXIT_SUCCESS;
    }
    if (errno != EINPROGRESS) {
        close(fd);
        return EXIT_FAILURE;
    }
    struct pollfd pfd = {.fd = fd, .events = POLLOUT};
    int ready = poll(&pfd, 1, 500);
    int err = 0;
    socklen_t errLen = sizeof(err);
    int ok = (ready == 1 && (pfd.revents & POLLOUT) &&
              getsockopt(fd, SOL_SOCKET, SO_ERROR, &err, &errLen) == 0 && err == 0);
    close(fd);
    return ok ? EXIT_SUCCESS : EXIT_FAILURE;
}

static void socketError(const char *interface, const char *operation) {
    int error = errno;
    syslog(LOG_ERR, "%s: %s: %s", interface, operation, strerror(error));
    fprintf(stderr, "tetherrevdhcp: %s: %s: %s\n", interface, operation, strerror(error));
}

static bool inspectInterface(const char *interface, bool *hasAddress,
                             bool *hasMac, uint8_t macOut[MAC_SIZE]) {
    struct ifaddrs *addresses;
    if (getifaddrs(&addresses) < 0) {
        return false;
    }
    bool foundAddress = false;
    bool foundMac = false;
    for (struct ifaddrs *item = addresses; item; item = item->ifa_next) {
        if (!item->ifa_addr || strcmp(item->ifa_name, interface) != 0) {
            continue;
        }
        if (item->ifa_addr->sa_family == AF_INET && (item->ifa_flags & IFF_UP)) {
            const struct sockaddr_in *address = (const struct sockaddr_in *)item->ifa_addr;
            if (ntohl(address->sin_addr.s_addr) == DeviceAddress) {
                foundAddress = true;
            }
        } else if (item->ifa_addr->sa_family == AF_LINK) {
            const struct sockaddr_dl *dl = (const struct sockaddr_dl *)item->ifa_addr;
            if (dl->sdl_alen == MAC_SIZE) {
                if (macOut) {
                    memcpy(macOut, LLADDR(dl), MAC_SIZE);
                }
                foundMac = true;
            }
        }
    }
    freeifaddrs(addresses);
    if (hasAddress) *hasAddress = foundAddress;
    if (hasMac) *hasMac = foundMac;
    return true;
}

static bool ownsDeviceAddress(const char *interface) {
    bool found = false;
    return inspectInterface(interface, &found, NULL, NULL) && found;
}

static int openBpf(const char *interface, unsigned int *bufLenOut) {
    int fd = -1;
    char device[32];
    for (int i = 0; i < 64; i++) {
        snprintf(device, sizeof(device), "/dev/bpf%d", i);
        fd = open(device, O_RDWR);
        if (fd >= 0) {
            break;
        }
        if (errno == EBUSY) {
            continue;
        }
        if (errno == ENOENT && i > 15) {
            break;
        }
        if (errno != ENOENT) {
            break;
        }
    }
    if (fd < 0) {
        socketError(interface, "open /dev/bpf");
        return -1;
    }

    struct ifreq ifr;
    memset(&ifr, 0, sizeof(ifr));
    strncpy(ifr.ifr_name, interface, sizeof(ifr.ifr_name) - 1);
    if (ioctl(fd, TETHERREV_BIOCSETIF, &ifr) < 0) {
        socketError(interface, "BIOCSETIF");
        close(fd);
        return -1;
    }

    unsigned int dlt = 0;
    if (ioctl(fd, TETHERREV_BIOCGDLT, &dlt) < 0 || dlt != TETHERREV_DLT_EN10MB) {
        syslog(LOG_ERR, "%s: unsupported BPF link type %u", interface, dlt);
        close(fd);
        return -1;
    }

    unsigned int yes = 1;
    unsigned int no = 0;
    struct timeval timeout = {.tv_sec = 5, .tv_usec = 0};
    if (ioctl(fd, TETHERREV_BIOCIMMEDIATE, &yes) < 0 ||
        ioctl(fd, TETHERREV_BIOCSRTIMEOUT, &timeout) < 0) {
        socketError(interface, "configure BPF timing");
        close(fd);
        return -1;
    }
    (void)ioctl(fd, TETHERREV_BIOCSHDRCMPLT, &yes);
    (void)ioctl(fd, TETHERREV_BIOCSSEESENT, &no);

    // Classic BPF filter: IPv4 + UDP + unfragmented + src port 68 + dst port 67.
    static struct tetherrev_bpf_insn filter[] = {
        {0x28, 0, 0, 12},
        {0x15, 0, 8, 0x0800u},
        {0x30, 0, 0, 23},
        {0x15, 0, 6, IPPROTO_UDP},
        {0x28, 0, 0, 20},
        {0x45, 4, 0, 0x3fffu},
        {0xb1, 0, 0, 14},
        {0x40, 0, 0, 14},
        {0x15, 0, 1, ((uint32_t)DHCP_CLIENT_PORT << 16) | DHCP_SERVER_PORT},
        {0x06, 0, 0, 0xffffu},
        {0x06, 0, 0, 0},
    };
    struct tetherrev_bpf_program program = {
        .bf_len = (unsigned int)(sizeof(filter) / sizeof(filter[0])),
        .bf_insns = filter,
    };
    if (ioctl(fd, TETHERREV_BIOCSETF, &program) < 0) {
        socketError(interface, "BIOCSETF (continuing with userspace filter)");
    }

    unsigned int bufLen = 0;
    if (ioctl(fd, TETHERREV_BIOCGBLEN, &bufLen) < 0 || bufLen < 2048u) {
        socketError(interface, "BIOCGBLEN");
        close(fd);
        return -1;
    }
    *bufLenOut = bufLen;
    return fd;
}

typedef struct {
    int fd;
    const char *interface;
    const uint8_t *localMac;
    Lease *lease;
    uint16_t ipId;
    uint8_t txFrame[MAX_FRAME_SIZE];
    Reply reply;
} BpfServeCtx;

static void handleBpfFrame(const uint8_t *frame, size_t frameLen, void *rawCtx) {
    BpfServeCtx *ctx = (BpfServeCtx *)rawCtx;
    const uint8_t *dhcp = NULL;
    size_t dhcpLen = 0;
    if (!parseEthernetDhcpFrame(frame, frameLen, ctx->localMac, &dhcp, &dhcpLen)) {
        return;
    }
    uint8_t response = buildReply(dhcp, dhcpLen, time(NULL), ctx->lease, &ctx->reply);
    if (!response) {
        return;
    }
    size_t txLen = buildEthernetDhcpFrame(ctx->txFrame, sizeof(ctx->txFrame),
                                          ctx->localMac, ctx->ipId++, &ctx->reply);
    if (!txLen || write(ctx->fd, ctx->txFrame, txLen) < 0) {
        socketError(ctx->interface, "write BPF DHCP reply");
        return;
    }
    const char *type = response == OFFER ? "OFFER" : response == ACK ? "ACK" : "NAK";
    syslog(LOG_NOTICE, "%s sent DHCP %s via bpf", ctx->interface, type);
    fprintf(stderr, "tetherrevdhcp: %s %s (bpf)\n", ctx->interface, type);
}

static int serveBpf(int fd, const char *interface, const uint8_t localMac[MAC_SIZE],
                    unsigned int bufLen) {
    uint8_t *buffer = malloc(bufLen);
    if (!buffer) {
        socketError(interface, "malloc BPF buffer");
        return EXIT_FAILURE;
    }
    fprintf(stderr, "tetherrevdhcp: %s BPF, lease 172.20.10.3/24\n", interface);
    syslog(LOG_NOTICE, "%s BPF, lease 172.20.10.3/24", interface);

    Lease lease = {0};
    BpfServeCtx ctx = {
        .fd = fd,
        .interface = interface,
        .localMac = localMac,
        .lease = &lease,
        .ipId = 1,
    };

    for (;;) {
        ssize_t n = read(fd, buffer, bufLen);
        if (n < 0) {
            if (errno == EINTR) continue;
            socketError(interface, "read BPF");
            break;
        }
        if (n == 0) {
            if (!ownsDeviceAddress(interface)) {
                syslog(LOG_NOTICE, "%s lost 172.20.10.2, stopping", interface);
                break;
            }
            continue;
        }
        (void)parseBpfBuffer(buffer, (size_t)n, handleBpfFrame, &ctx);
    }
    free(buffer);
    return EXIT_FAILURE;
}

static int openServer(const char *interface, unsigned int index) {
    int fd = socket(AF_INET, SOCK_DGRAM, IPPROTO_UDP);
    if (fd < 0) {
        socketError(interface, "socket");
        return -1;
    }
    int yes = 1;
    (void)setsockopt(fd, SOL_SOCKET, SO_REUSEADDR, &yes, sizeof(yes));
#ifdef SO_REUSEPORT
    (void)setsockopt(fd, SOL_SOCKET, SO_REUSEPORT, &yes, sizeof(yes));
#endif
    if (setsockopt(fd, IPPROTO_IP, IP_BOUND_IF, &index, sizeof(index)) < 0 ||
        setsockopt(fd, IPPROTO_IP, IP_RECVPKTINFO, &yes, sizeof(yes)) < 0 ||
        setsockopt(fd, SOL_SOCKET, SO_BROADCAST, &yes, sizeof(yes)) < 0) {
        socketError(interface, "bind socket to USB interface");
        close(fd);
        return -1;
    }
    struct sockaddr_in listenAddress = {
        .sin_len = sizeof(listenAddress),
        .sin_family = AF_INET,
        .sin_port = htons(DHCP_SERVER_PORT),
    };
    if (bind(fd, (struct sockaddr *)&listenAddress, sizeof(listenAddress)) < 0) {
        socketError(interface, "bind UDP/67");
        close(fd);
        return -1;
    }
    return fd;
}

static bool arrivedOnInterface(struct msghdr *message, unsigned int index) {
    if (message->msg_flags & (MSG_CTRUNC | MSG_TRUNC)) {
        return false;
    }
    for (struct cmsghdr *control = CMSG_FIRSTHDR(message); control;
         control = CMSG_NXTHDR(message, control)) {
        if (control->cmsg_level == IPPROTO_IP && control->cmsg_type == IP_PKTINFO &&
            control->cmsg_len == CMSG_LEN(sizeof(struct in_pktinfo))) {
            struct in_pktinfo info;
            memcpy(&info, CMSG_DATA(control), sizeof(info));
            uint32_t destination = ntohl(info.ipi_addr.s_addr);
            return info.ipi_ifindex == index &&
                   (destination == INADDR_BROADCAST || destination == SubnetBroadcast ||
                    destination == DeviceAddress);
        }
    }
    return false;
}

static ssize_t sendReply(int fd, Reply *reply) {
    uint32_t destinationIp = (reply->broadcast || reply->destination == LeaseAddress)
                           ? SubnetBroadcast : reply->destination;
    if (reply->data[CIADDR_OFFSET] || reply->data[CIADDR_OFFSET + 1] ||
        reply->data[CIADDR_OFFSET + 2] || reply->data[CIADDR_OFFSET + 3]) {
        destinationIp = reply->destination;
    }
    struct sockaddr_in destination = {
        .sin_len = sizeof(destination),
        .sin_family = AF_INET,
        .sin_port = htons(DHCP_CLIENT_PORT),
        .sin_addr = {htonl(destinationIp)},
    };
    struct iovec data = {reply->data, reply->size};
    union {
        struct cmsghdr alignment;
        uint8_t space[128];
    } control = {0};
    struct msghdr message = {
        .msg_name = &destination,
        .msg_namelen = sizeof(destination),
        .msg_iov = &data,
        .msg_iovlen = 1,
        .msg_control = control.space,
        .msg_controllen = CMSG_SPACE(sizeof(struct in_pktinfo)),
    };
    struct cmsghdr *address = CMSG_FIRSTHDR(&message);
    address->cmsg_level = IPPROTO_IP;
    address->cmsg_type = IP_PKTINFO;
    address->cmsg_len = CMSG_LEN(sizeof(struct in_pktinfo));
    struct in_pktinfo info = {
        .ipi_spec_dst = {htonl(DeviceAddress)},
    };
    memcpy(CMSG_DATA(address), &info, sizeof(info));
    return sendmsg(fd, &message, 0);
}

int main(int argc, char **argv) {
    if (argc == 2 && !strcmp(argv[1], "--preferences")) {
        return printPreferences();
    }
    if (argc == 2 && !strcmp(argv[1], "--notify")) {
        return notify_post("net.tetherrev.preferences") == NOTIFY_STATUS_OK
             ? EXIT_SUCCESS : EXIT_FAILURE;
    }
    if (argc == 2 && !strcmp(argv[1], "--notify-network")) {
        return notify_post("com.apple.system.config.network_change") == NOTIFY_STATUS_OK
             ? EXIT_SUCCESS : EXIT_FAILURE;
    }
    if (argc == 4 && !strcmp(argv[1], "--probe")) {
        return probeTcp(argv[2], argv[3]);
    }
    if (argc != 2) {
        fprintf(stderr, "usage: tetherrevdhcp USB_INTERFACE\n");
        return EXIT_FAILURE;
    }
    openlog("tetherrevdhcp", LOG_PID, LOG_DAEMON);
    const char *interface = argv[1];
    unsigned int index = if_nametoindex(interface);
    bool hasAddress = false;
    bool hasMac = false;
    uint8_t localMac[MAC_SIZE] = {0};
    if (!index || !inspectInterface(interface, &hasAddress, &hasMac, localMac) || !hasAddress) {
        syslog(LOG_ERR, "%s must be up with 172.20.10.2", interface);
        fprintf(stderr, "tetherrevdhcp: %s must be up with 172.20.10.2\n", interface);
        return EXIT_FAILURE;
    }

    if (hasMac) {
        unsigned int bufLen = 0;
        int bpfFd = openBpf(interface, &bufLen);
        if (bpfFd >= 0) {
            int result = serveBpf(bpfFd, interface, localMac, bufLen);
            close(bpfFd);
            return result;
        }
        syslog(LOG_WARNING, "%s BPF unavailable, falling back to UDP/67", interface);
    }

    int fd = openServer(interface, index);
    if (fd < 0) {
        return EXIT_FAILURE;
    }
    fprintf(stderr, "tetherrevdhcp: %s UDP/67 fallback, lease 172.20.10.3/24\n", interface);
    syslog(LOG_NOTICE, "%s UDP/67 fallback, lease 172.20.10.3/24", interface);
    Lease lease = {0};
    Reply reply;
    bool reportedScopeMismatch = false;
    for (;;) {
        uint8_t packet[DATAGRAM_SIZE];
        struct iovec data = {packet, sizeof(packet)};
        struct sockaddr_in sender = {0};
        union {
            struct cmsghdr alignment;
            uint8_t space[128];
        } control;
        struct msghdr message = {
            .msg_name = &sender,
            .msg_namelen = sizeof(sender),
            .msg_iov = &data,
            .msg_iovlen = 1,
            .msg_control = control.space,
            .msg_controllen = sizeof(control.space),
        };
        ssize_t size = recvmsg(fd, &message, 0);
        if (size < 0) {
            if (errno == EINTR) continue;
            socketError(interface, "recvmsg");
            break;
        }
        if (sender.sin_port != htons(DHCP_CLIENT_PORT)) {
            continue;
        }
        if (!arrivedOnInterface(&message, index)) {
            if (!reportedScopeMismatch) {
                syslog(LOG_NOTICE, "%s ignored DHCP outside its receive scope", interface);
                fprintf(stderr, "tetherrevdhcp: %s ignored DHCP outside its receive scope\n", interface);
                reportedScopeMismatch = true;
            }
            continue;
        }
        uint8_t response = buildReply(packet, (size_t)size, time(NULL), &lease, &reply);
        if (response) {
            if (sendReply(fd, &reply) < 0) {
                socketError(interface, "send DHCP reply");
            } else {
                const char *type = response == OFFER ? "OFFER" : response == ACK ? "ACK" : "NAK";
                syslog(LOG_NOTICE, "%s sent DHCP %s via udp", interface, type);
                fprintf(stderr, "tetherrevdhcp: %s %s (udp)\n", interface, type);
            }
        }
    }
    close(fd);
    return EXIT_FAILURE;
}

#endif
