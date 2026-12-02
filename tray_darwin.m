//go:build darwin

#import <Cocoa/Cocoa.h>

extern void mpsTrayShow(void);
extern void mpsTrayToggle(void);
extern void mpsTrayQuit(void);

@interface MPSTrayDelegate : NSObject
@property(nonatomic, strong) NSStatusItem *statusItem;
@property(nonatomic, strong) NSMenuItem *toggleItem;
@end

@implementation MPSTrayDelegate
- (void)showApp:(id)sender {
    // 关闭窗口采用 NSApp hide（Wails HideWindowOnClose），从托盘恢复时要先取消隐藏并激活。
    [NSApp unhide:nil];
    [NSApp activateIgnoringOtherApps:YES];
    mpsTrayShow();
}
- (void)toggleProxy:(id)sender { mpsTrayToggle(); }
- (void)quitApp:(id)sender { mpsTrayQuit(); }
@end

static MPSTrayDelegate *mpsDelegate;

void mps_tray_start(void *data, int length) {
    NSData *iconData = [NSData dataWithBytes:data length:(NSUInteger)length];
    dispatch_async(dispatch_get_main_queue(), ^{
        if (mpsDelegate != nil) return;
        mpsDelegate = [MPSTrayDelegate new];
        mpsDelegate.statusItem = [[NSStatusBar systemStatusBar] statusItemWithLength:NSSquareStatusItemLength];
        NSImage *image = [[NSImage alloc] initWithData:iconData];
        image.template = YES;
        image.size = NSMakeSize(18, 18);
        mpsDelegate.statusItem.button.image = image;
        mpsDelegate.statusItem.button.toolTip = @"MultiPort SOCKS";

        NSMenu *menu = [NSMenu new];
        NSMenuItem *show = [[NSMenuItem alloc] initWithTitle:@"显示 MultiPort SOCKS" action:@selector(showApp:) keyEquivalent:@""];
        show.target = mpsDelegate;
        [menu addItem:show];
        [menu addItem:[NSMenuItem separatorItem]];
        mpsDelegate.toggleItem = [[NSMenuItem alloc] initWithTitle:@"启动代理" action:@selector(toggleProxy:) keyEquivalent:@""];
        mpsDelegate.toggleItem.target = mpsDelegate;
        [menu addItem:mpsDelegate.toggleItem];
        [menu addItem:[NSMenuItem separatorItem]];
        NSMenuItem *quit = [[NSMenuItem alloc] initWithTitle:@"退出" action:@selector(quitApp:) keyEquivalent:@"q"];
        quit.target = mpsDelegate;
        [menu addItem:quit];
        mpsDelegate.statusItem.menu = menu;
    });
}

void mps_tray_update(int running) {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (mpsDelegate == nil) return;
        mpsDelegate.toggleItem.title = running ? @"停止代理" : @"启动代理";
    });
}

void mps_tray_stop(void) {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (mpsDelegate == nil) return;
        [[NSStatusBar systemStatusBar] removeStatusItem:mpsDelegate.statusItem];
        mpsDelegate = nil;
    });
}
