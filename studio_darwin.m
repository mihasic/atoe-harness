#import <Cocoa/Cocoa.h>
#import <AVFoundation/AVFoundation.h>
#import <AudioToolbox/AudioToolbox.h>

void startupError(const char *message) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        NSAlert *alert = [NSAlert new];
        alert.messageText = @"Atoe";
        alert.informativeText = [NSString stringWithUTF8String:message];
        [alert runModal];
    }
}

static AudioQueueRef queue;
static unsigned char samples[640000];
static size_t used;

static void receive(void *user, AudioQueueRef q, AudioQueueBufferRef b,
                    const AudioTimeStamp *time, UInt32 count,
                    const AudioStreamPacketDescription *packets) {
    size_t n = MIN(sizeof(samples)-used, b->mAudioDataByteSize);
    memcpy(samples+used, b->mAudioData, n);
    used += n;
    if (used < sizeof(samples)) AudioQueueEnqueueBuffer(q,b,0,NULL);
}

int endAudio(void *dest) {
    if (!queue) return 0;
    AudioQueueStop(queue,true);
    AudioQueueDispose(queue,true);
    queue = NULL;
    if (dest) memcpy(dest,samples,used);
    memset(samples,0,used);
    return (int)used;
}

int beginAudio(void) {
    AVAuthorizationStatus state = [AVCaptureDevice authorizationStatusForMediaType:AVMediaTypeAudio];
    if (state == AVAuthorizationStatusNotDetermined) {
        [AVCaptureDevice requestAccessForMediaType:AVMediaTypeAudio completionHandler:^(BOOL granted) {}];
        return 0;
    }
    if (state != AVAuthorizationStatusAuthorized) return 0;
    used = 0;
    AudioStreamBasicDescription fmt = {16000,kAudioFormatLinearPCM,
        kLinearPCMFormatFlagIsSignedInteger|kLinearPCMFormatFlagIsPacked,2,1,2,1,16,0};
    if (AudioQueueNewInput(&fmt,receive,NULL,NULL,NULL,0,&queue)) return 0;
    for (int i=0;i<3;i++) {
        AudioQueueBufferRef b;
        if (AudioQueueAllocateBuffer(queue,3200,&b) || AudioQueueEnqueueBuffer(queue,b,0,NULL)) {
            endAudio(NULL);
            return 0;
        }
    }
    if (AudioQueueStart(queue,NULL)) { endAudio(NULL); return 0; }
    return 1;
}

#import <Security/Security.h>
static NSDictionary *keyQuery(const char *account) {
    return @{(__bridge id)kSecClass:(__bridge id)kSecClassGenericPassword,
             (__bridge id)kSecAttrService:@"dev.atoe.studio",
             (__bridge id)kSecAttrAccount:[NSString stringWithUTF8String:account]};
}
int storeSecret(const char *account,const char *text) {
    @autoreleasepool {
        NSMutableDictionary *q = [keyQuery(account) mutableCopy];
        if (!*text) {
            OSStatus result = SecItemDelete((__bridge CFDictionaryRef)q);
            return result==errSecSuccess || result==errSecItemNotFound;
        }
        NSDictionary *attrs = @{(__bridge id)kSecValueData:[NSData dataWithBytes:text length:strlen(text)]};
        OSStatus result = SecItemUpdate((__bridge CFDictionaryRef)q,(__bridge CFDictionaryRef)attrs);
        if (result==errSecItemNotFound) {
            [q addEntriesFromDictionary:attrs];
            q[(__bridge id)kSecAttrAccessible] = (__bridge id)kSecAttrAccessibleWhenUnlockedThisDeviceOnly;
            result = SecItemAdd((__bridge CFDictionaryRef)q,NULL);
        }
        return result==errSecSuccess;
    }
}
char *loadSecret(const char *account) {
    @autoreleasepool {
        NSMutableDictionary *q = [keyQuery(account) mutableCopy];
        q[(__bridge id)kSecReturnData] = @YES;
        CFTypeRef data = NULL;
        if (SecItemCopyMatching((__bridge CFDictionaryRef)q,&data)!=errSecSuccess) return NULL;
        NSData *value = CFBridgingRelease(data);
        return strndup(value.bytes,value.length);
    }
}
