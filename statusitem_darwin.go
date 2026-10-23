//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>
#include <string.h>
#import <Cocoa/Cocoa.h>

static NSStatusItem *LyricsStatusItem(void) {
  // systray v1.2.2 owns this ivar on its application delegate.
  @try {
    id item = [(NSObject *)NSApp.delegate valueForKey:@"statusItem"];
    return [item isKindOfClass:[NSStatusItem class]] ? item : nil;
  } @catch (NSException *ex) {
    NSLog(@"lyrics-display: cannot access systray status item: %@", ex);
    return nil;
  }
}

// Build once per song/source/settings change, using the same font as the button.
// Frames end at composed-character boundaries so scrolling preserves emoji and accents.
char *BuildLyricsLayout(const char *jsonUTF8) {
  __block char *result = NULL;
  void (^build)(void) = ^{
    NSData *input = [[NSString stringWithUTF8String:jsonUTF8] dataUsingEncoding:NSUTF8StringEncoding];
    NSDictionary *request = [NSJSONSerialization JSONObjectWithData:input options:0 error:NULL];
    NSArray<NSString *> *lines = request[@"lines"];
    NSString *fallback = request[@"fallback"];
    NSString *prefix = request[@"prefix"];
    NSFont *font = LyricsStatusItem().button.font ?: [NSFont menuBarFontOfSize:0];
    NSDictionary *attributes = @{NSFontAttributeName: font};
    CGFloat prefixWidth = [prefix sizeWithAttributes:attributes].width;
    NSString *sample = [@"" stringByPaddingToLength:[request[@"slot_width"] unsignedIntegerValue]
                                      withString:@"　" startingAtIndex:0];
    CGFloat cap = [sample sizeWithAttributes:attributes].width;
    CGFloat widest = 0;
    for (NSString *line in lines) {
      widest = MAX(widest, [line sizeWithAttributes:attributes].width);
    }
    if (widest == 0) {
      widest = [fallback sizeWithAttributes:attributes].width;
    }
    BOOL automatic = [request[@"auto"] boolValue];
    CGFloat contentWidth = automatic ? MIN(widest, cap) : cap;
    CGFloat itemWidth = MAX(24.0, ceil(prefixWidth + contentWidth) + 12.0);
    CGFloat budget = itemWidth - 12.0;
    NSMutableDictionary *framesByLine = [NSMutableDictionary dictionary];
    for (NSString *line in [lines arrayByAddingObject:fallback]) {
      if (framesByLine[line] != nil) { continue; }
      NSMutableArray<NSNumber *> *boundaries = [NSMutableArray arrayWithObject:@0];
      [line enumerateSubstringsInRange:NSMakeRange(0, line.length)
                              options:NSStringEnumerationByComposedCharacterSequences
                           usingBlock:^(NSString *part, NSRange range, NSRange enclosing, BOOL *stop) {
        [boundaries addObject:@(NSMaxRange(range))];
      }];
      NSMutableArray<NSString *> *frames = [NSMutableArray array];
      for (NSUInteger start = 0; start + 1 < boundaries.count; start++) {
        NSUInteger end = start + 1;
        while (end + 1 < boundaries.count) {
          NSRange range = NSMakeRange(boundaries[start].unsignedIntegerValue,
              boundaries[end + 1].unsignedIntegerValue - boundaries[start].unsignedIntegerValue);
          NSString *candidate = [prefix stringByAppendingString:[line substringWithRange:range]];
          if ([candidate sizeWithAttributes:attributes].width > budget) { break; }
          end++;
        }
        NSRange range = NSMakeRange(boundaries[start].unsignedIntegerValue,
            boundaries[end].unsignedIntegerValue - boundaries[start].unsignedIntegerValue);
        [frames addObject:[line substringWithRange:range]];
        if (end == boundaries.count - 1) { break; }
      }
      if (frames.count == 0) { [frames addObject:@""]; }
      framesByLine[line] = frames;
    }
    NSData *output = [NSJSONSerialization dataWithJSONObject:@{@"width": @(itemWidth), @"frames": framesByLine, @"centered": @(!automatic)}
                                                   options:0 error:NULL];
    if (output != nil) {
      result = strdup([[NSString alloc] initWithData:output encoding:NSUTF8StringEncoding].UTF8String);
    }
  };
  if ([NSThread isMainThread]) { build(); }
  else { dispatch_sync(dispatch_get_main_queue(), build); }
  return result;
}

void SetStatusItemTitleAndWidth(const char *titleUTF8, double fixedWidth, int centered) {
  void (^apply)(void) = ^{
    NSStatusItem *item = LyricsStatusItem();
    if (item == nil) { return; }
    NSString *title = [NSString stringWithUTF8String:titleUTF8];
    NSFont *font = item.button.font ?: [NSFont menuBarFontOfSize:0];
    CGFloat width = fixedWidth;
    if (width <= 0) {
      width = ceil([title sizeWithAttributes:@{NSFontAttributeName: font}].width) + 12.0;
    }
    item.length = MAX(24.0, width);
    item.button.title = title;
    item.button.lineBreakMode = NSLineBreakByClipping;
    item.button.alignment = centered ? NSTextAlignmentCenter : NSTextAlignmentLeft;
  };
  if ([NSThread isMainThread]) { apply(); }
  else { dispatch_sync(dispatch_get_main_queue(), apply); }
}
*/
import "C"

import (
	"encoding/json"
	"unsafe"
)

type menuBarLayout struct {
	Centered bool                `json:"centered"`
	Width    float64             `json:"width"`
	Frames   map[string][]string `json:"frames"`
}

func buildMenuBarLayout(lines []string, fallback, prefix string, slotWidth int) menuBarLayout {
	if len(lines) == 0 {
		lines = []string{fallback}
	}
	cfg := config{SlotWidth: slotWidth}
	cfg.normalize()
	automatic := cfg.SlotWidth == autoSlotWidth
	limit := cfg.SlotWidth
	if automatic {
		limit = maxSlotWidth
	}
	request, _ := json.Marshal(struct {
		Lines     []string `json:"lines"`
		Fallback  string   `json:"fallback"`
		Prefix    string   `json:"prefix"`
		SlotWidth int      `json:"slot_width"`
		Auto      bool     `json:"auto"`
	}{lines, fallback, prefix, limit, automatic})
	input := C.CString(string(request))
	defer C.free(unsafe.Pointer(input))
	output := C.BuildLyricsLayout(input)
	if output == nil {
		return menuBarLayout{} // Fall back to fitting the title if native layout fails.
	}
	defer C.free(unsafe.Pointer(output))
	var layout menuBarLayout
	_ = json.Unmarshal([]byte(C.GoString(output)), &layout)
	return layout
}

func setMenuBarTitle(title string, width float64, centered bool) {
	ctitle := C.CString(title)
	defer C.free(unsafe.Pointer(ctitle))
	var center C.int
	if centered {
		center = 1
	}
	C.SetStatusItemTitleAndWidth(ctitle, C.double(width), center)
}
