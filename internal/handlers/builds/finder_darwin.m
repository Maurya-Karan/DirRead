//go:build darwin

#import <Cocoa/Cocoa.h>
#import <dispatch/dispatch.h>

// dirread_is_finder_frontmost returns 1 if Finder is currently the active app.
// NSWorkspace.frontmostApplication is not thread-safe, so background callers
// hop to the main queue where Gio's app.Main() runs the Cocoa event loop.
int dirread_is_finder_frontmost(void) {
    __block int result = 0;
    void (^check)(void) = ^{
        @autoreleasepool {
            NSRunningApplication *front = [[NSWorkspace sharedWorkspace] frontmostApplication];
            if (front != nil && [[front bundleIdentifier] isEqualToString:@"com.apple.finder"]) {
                result = 1;
            }
        }
    };
    if ([NSThread isMainThread]) {
        check();
    } else {
        dispatch_sync(dispatch_get_main_queue(), check);
    }
    return result;
}

// dirread_is_real_dir returns 1 if path exists, resolves to a directory, and is
// NOT a macOS package/bundle (.app, .pkg, .xcodeproj, .rtfd, .pages, etc.).
// Uses Foundation NSURL resource values, which are safe to call off the main thread.
int dirread_is_real_dir(const char *cpath) {
    if (cpath == NULL || cpath[0] == '\0') {
        return 0;
    }
    @autoreleasepool {
        NSString *path = [NSString stringWithUTF8String:cpath];
        if (path == nil) {
            return 0;
        }
        NSURL *url = [[NSURL fileURLWithPath:path] URLByResolvingSymlinksInPath];
        if (url == nil) {
            return 0;
        }
        NSNumber *isDir = nil;
        if (![url getResourceValue:&isDir forKey:NSURLIsDirectoryKey error:NULL] || ![isDir boolValue]) {
            return 0;
        }
        NSNumber *isPkg = nil;
        if ([url getResourceValue:&isPkg forKey:NSURLIsPackageKey error:NULL] && [isPkg boolValue]) {
            return 0;
        }
        return 1;
    }
}