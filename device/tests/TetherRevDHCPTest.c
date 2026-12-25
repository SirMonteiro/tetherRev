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

int main(void) {
    Lease lease = {0};
    Reply reply = {0};
    Reply request = packet(DISCOVER, 1, 0, 0xac140a03, 0);
    assert(buildReply(request.data, request.size, 1, &lease, &reply) == OFFER);
    assert(reply.destination == 0xac140aff);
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

    request = packet(DISCOVER, 1, 0, 0x0a2b0001, 0);
    assert(buildReply(request.data, request.size, 2, &lease, &reply) == OFFER);
    assert(getAddress(reply.data + YIADDR_OFFSET) == LeaseAddress);

    request = packet(REQUEST, 1, 0, LeaseAddress, 0x0a2b0003);
    assert(buildReply(request.data, request.size, 2, &lease, &reply) == 0);
    assert(lease.state == FREE);

    request = packet(REQUEST, 1, 0, 0x0a2b0001, 0);
    assert(buildReply(request.data, request.size, 3, &lease, &reply) == NAK);
    assert(reply.destination == SubnetBroadcast);
    assert(getAddress(reply.data + YIADDR_OFFSET) == 0);
    assert(option(&reply, OPT_MASK) == NULL);

    request = packet(REQUEST, 1, 0, LeaseAddress, DeviceAddress);
    assert(buildReply(request.data, request.size, 4, &lease, &reply) == ACK);
    assert(reply.destination == SubnetBroadcast);
    request = packet(DISCOVER, 2, 0, 0, 0);
    assert(buildReply(request.data, request.size, 5, &lease, &reply) == 0);

    request = packet(REQUEST, 1, LeaseAddress, 0, 0);
    assert(buildReply(request.data, request.size, 6, &lease, &reply) == ACK);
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

    puts("DHCP offer, selection, ACK/NAK, renewal, INFORM, release, decline, and rejected packets passed");
    return 0;
}
