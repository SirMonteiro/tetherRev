#define TETHERREV_DHCP_TEST
#include "../src/TetherRevDHCP.c"

#include <assert.h>

static Reply packet(uint8_t type, uint8_t client, uint32_t configured,
                    uint32_t requested, uint32_t server) {
    Reply message = {0};
    message.data[0] = 1;
    message.data[1] = 1;
    message.data[2] = MAC_SIZE;
    message.data[CHADDR_OFFSET] = 2;
    message.data[CHADDR_OFFSET + MAC_SIZE - 1] = client;
    putAddress(message.data + XID_OFFSET, 0x10203040);
    putAddress(message.data + CIADDR_OFFSET, configured);
    putAddress(message.data + HEADER_SIZE, 0x63825363);
    message.size = OPTIONS_START;
    addOption(&message, OPT_MESSAGE_TYPE, sizeof(type), &type);
    if (requested) addIPOption(&message, OPT_REQUESTED_IP, requested);
    if (server) addIPOption(&message, OPT_SERVER_ID, server);
    uint8_t identifier[] = {1, 2, 0, 0, 0, 0, client};
    addOption(&message, OPT_CLIENT_ID, sizeof(identifier), identifier);
    message.data[message.size++] = OPT_END;
    return message;
}

static const uint8_t *option(const Reply *reply, uint8_t type) {
    for (size_t i = OPTIONS_START; i < reply->size;) {
        uint8_t code = reply->data[i++];
        if (code == OPT_END) return NULL;
        if (code == OPT_PAD) continue;
        uint8_t length = reply->data[i++];
        if (code == type) return reply->data + i;
        i += length;
    }
    return NULL;
}

static size_t wrapClientFrame(uint8_t *frame, const uint8_t srcMac[MAC_SIZE],
                              const uint8_t dstMac[MAC_SIZE], uint32_t dstIp,
                              uint16_t flagsFrag, uint16_t sport, uint16_t dport,
                              const uint8_t *dhcp, size_t dhcpLen) {
    size_t udpLen = UDP_HEADER_SIZE + dhcpLen;
    size_t ipLen = IPV4_MIN_HEADER_SIZE + udpLen;
    memset(frame, 0, ETH_HEADER_SIZE + ipLen);
    memcpy(frame, dstMac, MAC_SIZE);
    memcpy(frame + MAC_SIZE, srcMac, MAC_SIZE);
    putUint16(frame + 12, 0x0800u);

    uint8_t *ip = frame + ETH_HEADER_SIZE;
    ip[0] = 0x45;
    putUint16(ip + 2, (uint16_t)ipLen);
    putUint16(ip + 6, flagsFrag);
    ip[8] = 64;
    ip[9] = IPPROTO_UDP;
    putAddress(ip + 12, 0);
    putAddress(ip + 16, dstIp);

    uint8_t *udp = ip + IPV4_MIN_HEADER_SIZE;
    putUint16(udp, sport);
    putUint16(udp + 2, dport);
    putUint16(udp + 4, (uint16_t)udpLen);
    memcpy(udp + UDP_HEADER_SIZE, dhcp, dhcpLen);
    return ETH_HEADER_SIZE + ipLen;
}

int main(void) {
    Lease lease = {0};
    Reply reply = {0};

    // Unicast-flag Discover (matching CachyOS NetworkManager capture: Flags=0x0000).
    Reply request = packet(DISCOVER, 1, 0, 0xac140a03, 0);
    assert(buildReply(request.data, request.size, 1, &lease, &reply) == OFFER);
    assert(!reply.broadcast);
    assert(reply.destination == 0xac140a03);
    assert(reply.destinationMac[0] == 2 && reply.destinationMac[5] == 1);
    assert(reply.size == MIN_REPLY_SIZE);
    assert(getAddress(reply.data + XID_OFFSET) == 0x10203040);
    assert(getAddress(reply.data + YIADDR_OFFSET) == 0xac140a03);
    assert(*option(&reply, OPT_MESSAGE_TYPE) == OFFER);
    assert(getAddress(option(&reply, OPT_MASK)) == SubnetMask);
    assert(getAddress(option(&reply, OPT_SERVER_ID)) == 0xac140a02);
    assert(getAddress(option(&reply, OPT_BROADCAST)) == 0xac140aff);
    assert(getAddress(option(&reply, OPT_LEASE_TIME)) == LEASE_SECONDS);
    assert(option(&reply, OPT_CLIENT_ID)[6] == 1);
    assert(option(&reply, 3) == NULL);
    assert(option(&reply, 6) == NULL);

    // Verify Ethernet + IPv4 + UDP reply framing and checksums.
    const uint8_t bridgeMac[MAC_SIZE] = {0x06, 0x54, 0x53, 0xa1, 0x28, 0x64};
    uint8_t txFrame[MAX_FRAME_SIZE];
    size_t txLen = buildEthernetDhcpFrame(txFrame, sizeof(txFrame), bridgeMac, 7, &reply);
    assert(txLen == ETH_HEADER_SIZE + IPV4_MIN_HEADER_SIZE + UDP_HEADER_SIZE + MIN_REPLY_SIZE);
    assert(memcmp(txFrame, reply.destinationMac, MAC_SIZE) == 0);
    assert(memcmp(txFrame + MAC_SIZE, bridgeMac, MAC_SIZE) == 0);
    assert(getUint16(txFrame + 12) == 0x0800u);
    assert(checksumFinish(checksumAccumulate(0, txFrame + ETH_HEADER_SIZE, IPV4_MIN_HEADER_SIZE)) == 0);
    uint8_t pseudo[12];
    putAddress(pseudo, DeviceAddress);
    putAddress(pseudo + 4, reply.destination);
    pseudo[8] = 0;
    pseudo[9] = IPPROTO_UDP;
    putUint16(pseudo + 10, (uint16_t)(UDP_HEADER_SIZE + reply.size));
    uint32_t udpCheck = checksumAccumulate(0, pseudo, sizeof(pseudo));
    udpCheck = checksumAccumulate(udpCheck, txFrame + ETH_HEADER_SIZE + IPV4_MIN_HEADER_SIZE,
                                  UDP_HEADER_SIZE + reply.size);
    assert(checksumFinish(udpCheck) == 0);

    // Broadcast-flag Discover must target L2/L3 broadcast.
    request = packet(DISCOVER, 1, 0, 0x0a2b0001, 0);
    request.data[FLAGS_OFFSET] = 0x80;
    assert(buildReply(request.data, request.size, 2, &lease, &reply) == OFFER);
    assert(reply.broadcast);
    assert(reply.destination == INADDR_BROADCAST);
    assert(memcmp(reply.destinationMac, BroadcastMac, MAC_SIZE) == 0);
    assert(getAddress(reply.data + YIADDR_OFFSET) == LeaseAddress);

    // Verify Ethernet client frame parsing (with DF bit set like Linux).
    const uint8_t clientMac[MAC_SIZE] = {0x06, 0x54, 0x53, 0x1a, 0x89, 0xaf};
    uint8_t rxFrame[MAX_FRAME_SIZE];
    size_t rxLen = wrapClientFrame(rxFrame, clientMac, BroadcastMac, INADDR_BROADCAST,
                                   0x4000u, DHCP_CLIENT_PORT, DHCP_SERVER_PORT,
                                   request.data, request.size);
    const uint8_t *parsedDhcp = NULL;
    size_t parsedLen = 0;
    assert(parseEthernetDhcpFrame(rxFrame, rxLen, bridgeMac, &parsedDhcp, &parsedLen));
    assert(parsedLen == request.size);
    assert(memcmp(parsedDhcp, request.data, request.size) == 0);

    // Reject self-sent, fragmented, wrong-port, wrong-dst, and non-IPv4 frames.
    assert(!parseEthernetDhcpFrame(rxFrame, rxLen, clientMac, &parsedDhcp, &parsedLen));
    rxLen = wrapClientFrame(rxFrame, clientMac, BroadcastMac, INADDR_BROADCAST,
                            0x2000u, DHCP_CLIENT_PORT, DHCP_SERVER_PORT,
                            request.data, request.size);
    assert(!parseEthernetDhcpFrame(rxFrame, rxLen, bridgeMac, &parsedDhcp, &parsedLen));
    rxLen = wrapClientFrame(rxFrame, clientMac, BroadcastMac, 0xc0a80107u,
                            0x4000u, DHCP_CLIENT_PORT, DHCP_SERVER_PORT,
                            request.data, request.size);
    assert(!parseEthernetDhcpFrame(rxFrame, rxLen, bridgeMac, &parsedDhcp, &parsedLen));
    rxLen = wrapClientFrame(rxFrame, clientMac, BroadcastMac, INADDR_BROADCAST,
                            0x4000u, 5353, DHCP_SERVER_PORT,
                            request.data, request.size);
    assert(!parseEthernetDhcpFrame(rxFrame, rxLen, bridgeMac, &parsedDhcp, &parsedLen));
    putUint16(rxFrame + 12, 0x0806u);
    assert(!parseEthernetDhcpFrame(rxFrame, rxLen, bridgeMac, &parsedDhcp, &parsedLen));

    request = packet(REQUEST, 1, 0, LeaseAddress, 0x0a2b0003);
    assert(buildReply(request.data, request.size, 2, &lease, &reply) == 0);
    assert(lease.state == FREE);

    request = packet(REQUEST, 1, 0, 0x0a2b0001, 0);
    assert(buildReply(request.data, request.size, 3, &lease, &reply) == NAK);
    assert(reply.broadcast);
    assert(reply.destination == INADDR_BROADCAST);
    assert(memcmp(reply.destinationMac, BroadcastMac, MAC_SIZE) == 0);
    assert(getAddress(reply.data + YIADDR_OFFSET) == 0);
    assert(option(&reply, OPT_MASK) == NULL);

    request = packet(REQUEST, 1, 0, LeaseAddress, DeviceAddress);
    assert(buildReply(request.data, request.size, 4, &lease, &reply) == ACK);
    assert(!reply.broadcast);
    assert(reply.destination == LeaseAddress);
    request = packet(DISCOVER, 2, 0, 0, 0);
    assert(buildReply(request.data, request.size, 5, &lease, &reply) == 0);

    request = packet(REQUEST, 1, LeaseAddress, 0, 0);
    assert(buildReply(request.data, request.size, 6, &lease, &reply) == ACK);
    assert(!reply.broadcast);
    assert(reply.destination == LeaseAddress);

    request = packet(INFORM, 1, LeaseAddress, 0, 0);
    assert(buildReply(request.data, request.size, 7, &lease, &reply) == ACK);
    assert(getAddress(reply.data + YIADDR_OFFSET) == 0);
    assert(option(&reply, OPT_LEASE_TIME) == NULL);

    request = packet(RELEASE, 1, LeaseAddress, 0, DeviceAddress);
    assert(buildReply(request.data, request.size, 8, &lease, &reply) == 0);
    request = packet(DISCOVER, 2, 0, 0, 0);
    assert(buildReply(request.data, request.size, 9, &lease, &reply) == OFFER);
    request = packet(DECLINE, 2, 0, LeaseAddress, DeviceAddress);
    assert(buildReply(request.data, request.size, 10, &lease, &reply) == 0);
    request = packet(DISCOVER, 3, 0, 0, 0);
    assert(buildReply(request.data, request.size, 11, &lease, &reply) == 0);
    assert(buildReply(request.data, request.size, 71, &lease, &reply) == OFFER);

    assert(buildReply(request.data, request.size - 1, 72, &lease, &reply) == 0);
    putAddress(request.data + GIADDR_OFFSET, 0x0a2b0003);
    assert(buildReply(request.data, request.size, 72, &lease, &reply) == 0);

    puts("DHCP offer, BPF framing/checksums, selection, ACK/NAK, renewal, INFORM, release, decline, and rejected packets passed");
    return 0;
}
