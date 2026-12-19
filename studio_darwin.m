#import <Cocoa/Cocoa.h>
#import <AVFoundation/AVFoundation.h>
#import <AudioToolbox/AudioToolbox.h>
#import "_cgo_export.h"

enum { Previous=101, Next, Create, Play, Talk, Idea, Apply, Undo, Status, Secret, Eye, KeyNote, Title, Settings, Cancel, Hint, Connect, GithubHint, Publish, ExitGame, Chat, Slot0, Slot1, Slot2, Slot3, Mascot, MascotSmall, OptionA, OptionB, DelegateChoice, SkipChoice, Done=0x8001 };
static NSControl *widgets[134];

static NSWindow *window;
static NSScrollView *thread;
static NSTimer *timeout;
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
        [AVCaptureDevice requestAccessForMediaType:AVMediaTypeAudio completionHandler:^(BOOL granted){
            dispatch_async(dispatch_get_main_queue(), ^{
                widgets[Status].stringValue = granted ? @"Microphone ready. Press Talk again." : @"Allow microphone access in System Settings.";
            });
        }];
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

void timer(int start) {
    [timeout invalidate];
    timeout = start ? [NSTimer scheduledTimerWithTimeInterval:20 repeats:NO block:^(NSTimer *t){
        studioEvent(Talk);
    }] : nil;
}
void allowStop(void) {
    widgets[Talk].enabled = YES;
    widgets[Play].hidden = YES;
    widgets[Cancel].hidden = NO;
}
void notifyUI(void) { dispatch_async(dispatch_get_main_queue(), ^{studioEvent(Done);}); }
void showControl(int key,int visible) {
    if (key==Chat) thread.hidden=!visible;
    else widgets[key].hidden=!visible;
}
void lockUI(int on,int undo,int count) {
    for (int i=Previous;i<=Undo;i++) widgets[i].enabled = !on;
    widgets[Previous].enabled = widgets[Next].enabled = !on && count>1;
    widgets[Settings].enabled = !on; widgets[Publish].enabled = !on;
    widgets[Undo].enabled = !on && undo;
    widgets[Cancel].hidden = YES;
    widgets[Play].hidden = widgets[Talk].hidden; widgets[ExitGame].enabled = !on;
}
void setValue(int key,const char *s) {
    NSString *text = [NSString stringWithUTF8String:s];
    if (key==Status) widgets[Status].hidden = !text.length;
    if (key==Chat) {
        NSTextView *view=(NSTextView *)thread.documentView;
        view.string=text;
        [view scrollRangeToVisible:NSMakeRange(text.length,0)];
    } else if ([widgets[key] isKindOfClass:NSButton.class]) [(NSButton *)widgets[key] setTitle:text];
    else widgets[key].stringValue = text;
}
char *getValue(int key) { return (char *)widgets[key].stringValue.UTF8String; }
int launch(const char *url) {
    return [[NSWorkspace sharedWorkspace] openURL:[NSURL URLWithString:[NSString stringWithUTF8String:url]]];
}

@interface RevealButton : NSButton
@property(nonatomic,strong) NSTextField *plain;
@end
@implementation RevealButton
- (void)hideKey {
    self.plain.hidden=YES;
    self.plain.stringValue=@"";
    widgets[Secret].hidden=widgets[Eye].hidden;
}
- (void)mouseDown:(NSEvent *)event {
    self.plain.stringValue=widgets[Secret].stringValue;
    self.plain.hidden=NO;
    widgets[Secret].hidden=YES;
    @try { [super mouseDown:event]; } @finally { [self hideKey]; }
}
@end

@interface Studio : NSObject <NSApplicationDelegate,NSTextFieldDelegate>
@end
@implementation Studio
- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)app { return YES; }
- (void)applicationWillTerminate:(NSNotification *)note { studioEvent(Secret); endAudio(NULL); }
- (void)applicationWillResignActive:(NSNotification *)note { [(RevealButton *)widgets[Eye] hideKey]; }
- (void)controlTextDidChange:(NSNotification *)note { studioEvent(KeyNote); }
- (void)press:(NSControl *)control { studioEvent((int)control.tag); }
- (void)put:(NSControl *)control key:(int)key frame:(NSRect)rect {
    control.frame = rect;
    if (key) {
        widgets[key] = control;
        control.tag = key;
        control.target = self;
        control.action = @selector(press:);
    }
    [window.contentView addSubview:control];
}
- (void)button:(int)key text:(NSString *)text frame:(NSRect)rect {
    NSButton *btn = [NSButton buttonWithTitle:text target:self action:@selector(press:)];
    btn.bordered = NO;
    btn.wantsLayer = YES;
    btn.layer.cornerRadius = 16;
    btn.font = [NSFont boldSystemFontOfSize:key==Talk||key==Create?30:key==Settings?15:21];
    NSColor *color = NSColor.controlBackgroundColor;
    if (key==Talk || key==Create) color = [NSColor colorWithRed:.35 green:.24 blue:.88 alpha:1];
    if (key==Play) color = [NSColor colorWithRed:.03 green:.48 blue:.38 alpha:1];
    if (key==Apply || key==OptionA || key==OptionB) color = [NSColor colorWithRed:.10 green:.33 blue:.77 alpha:1];
    if (key==Cancel) color = NSColor.systemRedColor;
    if (key==Talk || key==Create || key==Play || key==Apply || key==OptionA || key==OptionB || key==Cancel) btn.contentTintColor = NSColor.whiteColor;
    btn.layer.backgroundColor = color.CGColor;
    [self put:btn key:key frame:rect];
}
- (void)applicationDidFinishLaunching:(NSNotification *)note {
    window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0,0,620,608)
        styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable|NSWindowStyleMaskMiniaturizable
        backing:NSBackingStoreBuffered defer:NO];
    window.title = @"Atoe";
    window.releasedWhenClosed = NO;
    NSImage *poepsik = [NSImage imageNamed:@"poepsik.png"];
    if (poepsik) {
        for(int i=Mascot;i<=MascotSmall;i++) {
            NSImageView *art = [[NSImageView alloc] initWithFrame:
                i==Mascot ? NSMakeRect(174,82,272,316) : NSMakeRect(128,524,66,78)];
            art.image = poepsik;
            art.imageScaling = NSImageScaleProportionallyUpOrDown;
            art.accessibilityLabel = @"Poepsik waving with a game controller";
            widgets[i]=art;
            [window.contentView addSubview:art];
        }
    }
    [self button:Previous text:@"◀" frame:NSMakeRect(24,20,76,52)];
    NSTextField *heading = [NSTextField labelWithString:@""];
    heading.font = [NSFont boldSystemFontOfSize:22];
    heading.alignment = NSTextAlignmentCenter;
    heading.lineBreakMode = NSLineBreakByTruncatingTail;
    [self put:heading key:Title frame:NSMakeRect(149,548,322,36)];
    [self button:Next text:@"▶" frame:NSMakeRect(324,20,76,52)];
    [self button:Create text:@"+ New game" frame:NSMakeRect(24,408,572,106)];
    [self button:ExitGame text:@"‹ Exit" frame:NSMakeRect(24,536,116,54)];
    for(int i=0;i<4;i++){
        [self button:Slot0+i text:@"" frame:NSMakeRect(24+294*(i%2),300-212*(i/2),278,94)];
    }
    thread=[NSTextView scrollableTextView];
    thread.frame=NSMakeRect(24,420,572,104);
    NSTextView *messages=(NSTextView *)thread.documentView;
    messages.editable=NO;
    messages.font=[NSFont systemFontOfSize:18];
    messages.textContainerInset=NSMakeSize(10,6);
    [window.contentView addSubview:thread];
    [self button:Talk text:@"🎤  Talk" frame:NSMakeRect(24,308,356,102)];
    [self button:Play text:@"▶  Play" frame:NSMakeRect(396,308,200,102)];
    [self button:Cancel text:@"Cancel" frame:NSMakeRect(396,308,200,102)];
    NSTextField *status = [NSTextField labelWithString:@""];
    status.font = [NSFont systemFontOfSize:17 weight:NSFontWeightMedium];
    status.alignment = NSTextAlignmentCenter;
    [self put:status key:Status frame:NSMakeRect(20,265,580,26)];
    NSTextField *idea = [NSTextField textFieldWithString:@""];
    idea.placeholderString = @"Or type here…  “Make my ship green”";
    idea.font = [NSFont systemFontOfSize:20];
    idea.cell.wraps = YES;
    [self put:idea key:Idea frame:NSMakeRect(24,182,572,70)];
    [self button:OptionA text:@"" frame:NSMakeRect(24,182,278,70)];
    [self button:OptionB text:@"" frame:NSMakeRect(318,182,278,70)];
    [self button:SkipChoice text:@"Skip" frame:NSMakeRect(24,94,180,72)];
    [self button:DelegateChoice text:@"You pick!" frame:NSMakeRect(220,94,376,72)];
    [self button:Undo text:@"↶  Undo" frame:NSMakeRect(24,94,180,72)];
    [self button:Apply text:@"★  Make it!" frame:NSMakeRect(220,94,376,72)];
    [self button:Publish text:@"↑  Publish" frame:NSMakeRect(24,20,180,52)];
    [self button:Settings text:@"Settings" frame:NSMakeRect(440,20,156,52)];
    NSTextField *hint = [NSTextField labelWithString:@"OpenRouter key"];
    hint.font = [NSFont boldSystemFontOfSize:22];
    [self put:hint key:Hint frame:NSMakeRect(24,453,560,36)];
    NSSecureTextField *key = [NSSecureTextField new];
    key.placeholderString = @"Paste a key to enable voice and AI";
    key.delegate=self;
    key.font=[NSFont systemFontOfSize:20];
    [self put:key key:Secret frame:NSMakeRect(24,376,490,62)];
    RevealButton *eye=[[RevealButton alloc] initWithFrame:NSZeroRect];
    eye.image=[NSImage imageWithSystemSymbolName:@"eye" accessibilityDescription:@"Hold to show key"];
    eye.bezelStyle=NSBezelStyleRegularSquare;
    eye.toolTip=@"Hold to show key";
    eye.plain=[NSTextField wrappingLabelWithString:@""];
    eye.plain.frame=key.frame;
    eye.plain.font=[NSFont monospacedSystemFontOfSize:14 weight:NSFontWeightRegular];
    eye.plain.lineBreakMode=NSLineBreakByCharWrapping;
    eye.plain.hidden=YES;
    [window.contentView addSubview:eye.plain];
    [self put:eye key:Eye frame:NSMakeRect(526,376,70,62)];
    [self put:[NSTextField labelWithString:@""] key:KeyNote frame:NSMakeRect(24,326,572,38)];
    [self put:[NSTextField labelWithString:@"GitHub"] key:GithubHint frame:NSMakeRect(24,222,572,24)];
    [self button:Connect text:@"Log in with GitHub" frame:NSMakeRect(24,128,572,74)];
    window.initialFirstResponder = widgets[Create];
    studioEvent(0);
    [window center];
    [window makeKeyAndOrderFront:nil];
    [NSApp activateIgnoringOtherApps:YES];
}
@end

void runStudio(int valid) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
        if (!valid) {
            NSAlert *alert = [NSAlert new];
            alert.messageText = @"Could not open your game library. No changes were made.";
            [alert runModal];
            return;
        }
        NSMenu *bar = [NSMenu new];
        NSMenu *app = [NSMenu new];
        [app addItemWithTitle:@"Quit Atoe" action:@selector(terminate:) keyEquivalent:@"q"];
        [bar addItemWithTitle:@"Atoe" action:nil keyEquivalent:@""].submenu = app;
        NSMenu *edit = [[NSMenu alloc] initWithTitle:@"Edit"];
        [edit addItemWithTitle:@"Cut" action:@selector(cut:) keyEquivalent:@"x"];
        [edit addItemWithTitle:@"Copy" action:@selector(copy:) keyEquivalent:@"c"];
        [edit addItemWithTitle:@"Paste" action:@selector(paste:) keyEquivalent:@"v"];
        [edit addItemWithTitle:@"Select All" action:@selector(selectAll:) keyEquivalent:@"a"];
        [bar addItemWithTitle:@"Edit" action:nil keyEquivalent:@""].submenu = edit;
        NSApp.mainMenu = bar;
        __attribute__((objc_precise_lifetime)) Studio *delegate = [Studio new];
        NSApp.delegate = delegate;
        [NSApp run];
    }
}

#import <Security/Security.h>
static NSDictionary *keyQuery(const char *account) {
    return @{(__bridge id)kSecClass:(__bridge id)kSecClassGenericPassword,
             (__bridge id)kSecAttrService:@"dev.atoe.studio",
             (__bridge id)kSecAttrAccount:[NSString stringWithUTF8String:account]};
}
int storeSecret(const char *account,const char *text) {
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
char *loadSecret(const char *account) {
    NSMutableDictionary *q = [keyQuery(account) mutableCopy];
    q[(__bridge id)kSecReturnData] = @YES;
    CFTypeRef data = NULL;
    if (SecItemCopyMatching((__bridge CFDictionaryRef)q,&data)!=errSecSuccess) return NULL;
    NSData *value = CFBridgingRelease(data);
    return strndup(value.bytes,value.length);
}

int confirmAction(const char *title,const char *text) {
    NSAlert *alert = [NSAlert new];
    alert.messageText = [NSString stringWithUTF8String:title];
    alert.informativeText = [NSString stringWithUTF8String:text];
    [alert addButtonWithTitle:@"Cancel"];
    [alert addButtonWithTitle:@"Continue"];
    return [alert runModal]==NSAlertSecondButtonReturn;
}
