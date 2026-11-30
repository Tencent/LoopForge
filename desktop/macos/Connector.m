#import <Cocoa/Cocoa.h>

@interface LoopForgeConnector : NSObject <NSApplicationDelegate>
@property (nonatomic, strong) NSMutableArray<NSURL *> *pending;
@property (nonatomic, strong) NSTask *current;
@end

@implementation LoopForgeConnector

- (instancetype)init {
    self = [super init];
    if (self) self.pending = [NSMutableArray array];
    return self;
}

- (void)applicationDidFinishLaunching:(NSNotification *)notification {
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 600 * NSEC_PER_MSEC), dispatch_get_main_queue(), ^{
        if (self.current || self.pending.count) return;
        [self alert:@"LoopForge 连接器已就绪"
             detail:@"回到工作区，选择「本地 Visual Studio Code」。首次连接时，请在浏览器中授权此设备。"];
        [NSApp terminate:nil];
    });
}

- (void)application:(NSApplication *)application openURLs:(NSArray<NSURL *> *)urls {
    for (NSURL *url in urls) {
        if ([url.scheme isEqualToString:@"loopforge"] && [url.host isEqualToString:@"workspace"]) {
            [self.pending addObject:url];
        }
    }
    if (!self.current && self.pending.count) [self openNext];
}

- (void)openNext {
    if (!self.pending.count) {
        [NSApp terminate:nil];
        return;
    }
    NSURL *url = self.pending.firstObject;
    [self.pending removeObjectAtIndex:0];
    NSURL *runner = [NSBundle.mainBundle URLForAuxiliaryExecutable:@"agentflow-runner"];
    if (!runner) {
        [self alert:@"无法启动 LoopForge 连接器" detail:@"请重新安装完整的连接器应用。"];
        [NSApp terminate:nil];
        return;
    }

    NSError *error = nil;
    NSString *config = [self sshConfigPath:&error];
    if (error) {
        [self alert:@"无法读取 VS Code 设置" detail:error.localizedDescription];
        [self openNext];
        return;
    }
    NSMutableArray<NSString *> *arguments = [NSMutableArray arrayWithArray:@[@"desktop-ssh", @"open"]];
    if (config.length) [arguments addObjectsFromArray:@[@"--ssh-config", config]];
    [arguments addObject:url.absoluteString];

    NSTask *task = [NSTask new];
    NSPipe *stderrPipe = [NSPipe pipe];
    task.executableURL = runner;
    task.arguments = arguments;
    task.standardOutput = NSFileHandle.fileHandleWithNullDevice;
    task.standardError = stderrPipe;
    task.terminationHandler = ^(NSTask *process) {
        NSData *data = [stderrPipe.fileHandleForReading readDataToEndOfFile];
        NSString *message = [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding];
        dispatch_async(dispatch_get_main_queue(), ^{
            if (process.terminationStatus != 0) {
                [self alert:@"无法打开 LoopForge 工作区" detail:message.length ? message : @"请从网页重新打开工作区。"];
            }
            self.current = nil;
            [self openNext];
        });
    };
    if (![task launchAndReturnError:&error]) {
        [self alert:@"无法启动 LoopForge 连接器" detail:error.localizedDescription];
        [self openNext];
        return;
    }
    self.current = task;
}

- (NSString *)sshConfigPath:(NSError **)error {
    NSURL *settings = [NSFileManager.defaultManager.homeDirectoryForCurrentUser
        URLByAppendingPathComponent:@"Library/Application Support/Code/User/settings.json"];
    if (![NSFileManager.defaultManager fileExistsAtPath:settings.path]) return nil;
    NSData *data = [NSData dataWithContentsOfURL:settings options:0 error:error];
    if (!data) return nil;
    id parsed = [NSJSONSerialization JSONObjectWithData:data options:NSJSONReadingJSON5Allowed error:error];
    if (![parsed isKindOfClass:NSDictionary.class]) return nil;
    id config = parsed[@"remote.SSH.configFile"];
    return [config isKindOfClass:NSString.class] ? [config stringByExpandingTildeInPath] : nil;
}

- (void)alert:(NSString *)title detail:(NSString *)detail {
    NSAlert *dialog = [NSAlert new];
    dialog.messageText = title;
    dialog.informativeText = detail;
    [dialog addButtonWithTitle:@"确定"];
    if (@available(macOS 14.0, *)) [NSApp activate];
    else [NSApp activateIgnoringOtherApps:YES];
    [dialog runModal];
}

@end

int main(void) {
    @autoreleasepool {
        NSApplication *app = NSApplication.sharedApplication;
        static LoopForgeConnector *connector;
        connector = [LoopForgeConnector new];
        [app setActivationPolicy:NSApplicationActivationPolicyAccessory];
        app.delegate = connector;
        [app run];
    }
    return 0;
}
