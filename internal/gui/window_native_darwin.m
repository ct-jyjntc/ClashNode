#import <Cocoa/Cocoa.h>

static BOOL clashNodeWindowButtonsAdjusted = NO;

void clashnode_offset_window_buttons(void *windowPtr, double verticalOffset) {
	if (clashNodeWindowButtonsAdjusted || windowPtr == NULL) {
		return;
	}
	NSWindow *window = (NSWindow *)windowPtr;
	NSArray<NSNumber *> *types = @[
		@(NSWindowCloseButton),
		@(NSWindowMiniaturizeButton),
		@(NSWindowZoomButton)
	];
	NSMutableArray<NSButton *> *buttons = [NSMutableArray arrayWithCapacity:types.count];
	for (NSNumber *type in types) {
		NSButton *button = [window standardWindowButton:(NSWindowButton)type.integerValue];
		if (button == nil) {
			return;
		}
		[buttons addObject:button];
	}
	for (NSButton *button in buttons) {
		NSRect frame = button.frame;
		frame.origin.y += verticalOffset;
		[button setFrameOrigin:frame.origin];
	}
	clashNodeWindowButtonsAdjusted = YES;
}
