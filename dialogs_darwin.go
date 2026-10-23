//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>
#import <Cocoa/Cocoa.h>

int ShowLyricsDialog(const char *heading, const char *body, const char *first,
                     const char *second, const char *third) {
  __block int choice = -1;
  void (^show)(void) = ^{
    NSAlert *alert = [[NSAlert alloc] init];
    alert.messageText = [NSString stringWithUTF8String:heading];
    alert.informativeText = [NSString stringWithUTF8String:body];
    alert.alertStyle = NSAlertStyleInformational;
    [alert addButtonWithTitle:[NSString stringWithUTF8String:first]];
    if (second[0] != '\0') {
      [alert addButtonWithTitle:[NSString stringWithUTF8String:second]];
    }
    if (third[0] != '\0') {
      [alert addButtonWithTitle:[NSString stringWithUTF8String:third]];
    }
    [NSApp activateIgnoringOtherApps:YES];
    choice = (int)([alert runModal] - NSAlertFirstButtonReturn);
  };
  if ([NSThread isMainThread]) {
    show();
  } else {
    dispatch_sync(dispatch_get_main_queue(), show);
  }
  return choice;
}
*/
import "C"
import "unsafe"

func showAppDialog(heading, body, first, second, third string) int {
	values := []string{heading, body, first, second, third}
	var args [5]*C.char
	for i, value := range values {
		args[i] = C.CString(value)
		defer C.free(unsafe.Pointer(args[i]))
	}
	return int(C.ShowLyricsDialog(args[0], args[1], args[2], args[3], args[4]))
}
