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
    XID_OFFSET = 4,
    FLAGS_OFFSET = 10,
    CIADDR_OFFSET = 12,
    YIADDR_OFFSET = 16,
    GIADDR_OFFSET = 24,
    CHADDR_OFFSET = 28,
    MAC_SIZE = 6,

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
} Reply;

static uint32_t getAddress(const uint8_t *data) {
    uint32_t value;
    memcpy(&value, data, sizeof(value));
    return ntohl(value);
}

static void putAddress(uint8_t *data, uint32_t value) {
    value = htonl(value);
    memcpy(data, &value, sizeof(value));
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
    // Older Darwin can rewrite limited broadcast using the first IPv4 interface.
    reply->destination = SubnetBroadcast;
    if (response != NAK) {
        if (request.type != INFORM) {
            putAddress(reply->data + YIADDR_OFFSET, LeaseAddress);
        }
        if (request.configuredAddress) {
            putAddress(reply->data + CIADDR_OFFSET, request.configuredAddress);
            reply->destination = request.configuredAddress;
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

#ifndef TETHERREV_DHCP_TEST

#include <CoreFoundation/CoreFoundation.h>
#include <errno.h>
#include <ifaddrs.h>
#include <net/if.h>
#include <stdlib.h>
#include <sys/socket.h>
#include <syslog.h>
#include <unistd.h>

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
    printf("%d %d %s\n", preferenceEnabled(prefs, CFSTR("Enabled")),
           preferenceEnabled(prefs, CFSTR("WAN")), interface);
    if (plist) CFRelease(plist);
    return EXIT_SUCCESS;
}

static void socketError(const char *interface, const char *operation) {
    int error = errno;
    syslog(LOG_ERR, "%s: %s: %s", interface, operation, strerror(error));
    fprintf(stderr, "tetherrevdhcp: %s: %s: %s\n", interface, operation, strerror(error));
}

static bool ownsDeviceAddress(const char *interface) {
    struct ifaddrs *addresses;
    if (getifaddrs(&addresses) < 0) {
        return false;
    }
    bool found = false;
    for (struct ifaddrs *item = addresses; item; item = item->ifa_next) {
        if (item->ifa_addr && item->ifa_addr->sa_family == AF_INET &&
            !strcmp(item->ifa_name, interface) && (item->ifa_flags & IFF_UP)) {
            const struct sockaddr_in *address = (const struct sockaddr_in *)item->ifa_addr;
            if (ntohl(address->sin_addr.s_addr) == DeviceAddress) {
                found = true;
                break;
            }
        }
    }
    freeifaddrs(addresses);
    return found;
}

static int openServer(const char *interface, unsigned int index) {
    int fd = socket(AF_INET, SOCK_DGRAM, IPPROTO_UDP);
    if (fd < 0) {
        socketError(interface, "socket");
        return -1;
    }
    int yes = 1;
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
    struct sockaddr_in destination = {
        .sin_len = sizeof(destination),
        .sin_family = AF_INET,
        .sin_port = htons(DHCP_CLIENT_PORT),
        .sin_addr = {htonl(reply->destination)},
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
    if (argc != 2) {
        fprintf(stderr, "usage: tetherrevdhcp USB_INTERFACE\n");
        return EXIT_FAILURE;
    }
    openlog("tetherrevdhcp", LOG_PID, LOG_DAEMON);
    const char *interface = argv[1];
    unsigned int index = if_nametoindex(interface);
    if (!index || !ownsDeviceAddress(interface)) {
        syslog(LOG_ERR, "%s must be up with 172.20.10.2", interface);
        fprintf(stderr, "tetherrevdhcp: %s must be up with 172.20.10.2\n", interface);
        return EXIT_FAILURE;
    }
    int fd = openServer(interface, index);
    if (fd < 0) {
        return EXIT_FAILURE;
    }
    fprintf(stderr, "tetherrevdhcp: %s UDP/67, lease 172.20.10.3/24\n", interface);
    syslog(LOG_NOTICE, "%s UDP/67, lease 172.20.10.3/24", interface);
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
                syslog(LOG_INFO, "%s sent DHCP %s", interface, type);
                fprintf(stderr, "tetherrevdhcp: %s %s\n", interface, type);
            }
        }
    }
    close(fd);
    return EXIT_FAILURE;
}

#endif
