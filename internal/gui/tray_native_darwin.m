#import <Cocoa/Cocoa.h>
#import <dispatch/dispatch.h>
#include <stdlib.h>
#include <string.h>

extern void clashnode_tray_action(int action);
extern void clashnode_tray_ready(void);

@interface ClashNodeTrayTarget : NSObject
- (void)trayMenuAction:(NSMenuItem *)sender;
@end

@implementation ClashNodeTrayTarget
- (void)trayMenuAction:(NSMenuItem *)sender {
	clashnode_tray_action((int)sender.tag);
}
@end

static NSStatusItem *clashNodeStatusItem = nil;
static NSMenu *clashNodeTrayMenu = nil;
static ClashNodeTrayTarget *clashNodeTrayTarget = nil;
static NSMenu *clashNodeGroupsMenu = nil;
static NSMenuItem *clashNodeGroupsParent = nil;

static NSMenuItem *addMenuItem(NSString *title, NSInteger tag, BOOL checkbox) {
	NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:title action:@selector(trayMenuAction:) keyEquivalent:@""];
	[item setTarget:clashNodeTrayTarget];
	[item setTag:tag];
	if (checkbox) {
		[item setState:NSControlStateValueOff];
	}
	[clashNodeTrayMenu addItem:item];
	[item release];
	return item;
}

void clashnode_tray_create(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (clashNodeStatusItem != nil) {
			return;
		}
		clashNodeTrayTarget = [[ClashNodeTrayTarget alloc] init];
		clashNodeTrayMenu = [[NSMenu alloc] initWithTitle:@"ClashNode"];
		[clashNodeTrayMenu setAutoenablesItems:NO];

		addMenuItem(@"显示", 1, NO);
		addMenuItem(@"启动", 2, NO);
		addMenuItem(@"网速统计", 3, YES);
		[clashNodeTrayMenu addItem:[NSMenuItem separatorItem]];
		addMenuItem(@"规则", 4, NO);
		addMenuItem(@"全局", 5, NO);
		addMenuItem(@"直连", 6, NO);

		clashNodeGroupsMenu = [[NSMenu alloc] initWithTitle:@"策略组"];
		[clashNodeGroupsMenu setAutoenablesItems:NO];
		clashNodeGroupsParent = [[NSMenuItem alloc] initWithTitle:@"策略组" action:nil keyEquivalent:@""];
		clashNodeGroupsParent.submenu = clashNodeGroupsMenu;
		clashNodeGroupsParent.enabled = NO;
		[clashNodeTrayMenu addItem:clashNodeGroupsParent];

		[clashNodeTrayMenu addItem:[NSMenuItem separatorItem]];
		addMenuItem(@"TUN", 7, YES);
		addMenuItem(@"系统代理", 8, YES);
		[clashNodeTrayMenu addItem:[NSMenuItem separatorItem]];
		addMenuItem(@"开机启动", 9, YES);
		addMenuItem(@"复制环境变量", 10, NO);
		[clashNodeTrayMenu addItem:[NSMenuItem separatorItem]];
		addMenuItem(@"退出", 11, NO);

		clashNodeStatusItem = [[[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength] retain];
		[clashNodeStatusItem.button setImagePosition:NSImageOnly];
		[clashNodeStatusItem.button setImageScaling:NSImageScaleProportionallyDown];
		clashNodeStatusItem.button.title = @"";
		clashNodeStatusItem.menu = clashNodeTrayMenu;
		clashnode_tray_ready();
	});
}

void clashnode_tray_destroy(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (clashNodeStatusItem != nil) {
			clashNodeStatusItem.menu = nil;
			[[NSStatusBar systemStatusBar] removeStatusItem:clashNodeStatusItem];
			[clashNodeStatusItem release];
			clashNodeStatusItem = nil;
		}
		if (clashNodeTrayMenu != nil) {
			[clashNodeTrayMenu release];
			clashNodeTrayMenu = nil;
		}
		if (clashNodeGroupsMenu != nil) {
			[clashNodeGroupsMenu release];
			clashNodeGroupsMenu = nil;
		}
		[clashNodeGroupsParent release];
		clashNodeGroupsParent = nil;
		if (clashNodeTrayTarget != nil) {
			[clashNodeTrayTarget release];
			clashNodeTrayTarget = nil;
		}
	});
}

void clashnode_tray_set_groups(const unsigned char *bytes, int length) {
	if (bytes == NULL || length <= 0) {
		return;
	}
	NSData *data = [[NSData alloc] initWithBytes:bytes length:(NSUInteger)length];
	dispatch_async(dispatch_get_main_queue(), ^{
		if (clashNodeGroupsMenu == nil) {
			[data release];
			return;
		}
		[clashNodeGroupsMenu removeAllItems];
		NSError *error = nil;
		id value = [NSJSONSerialization JSONObjectWithData:data options:0 error:&error];
		[data release];
		if (error != nil || ![value isKindOfClass:[NSArray class]]) {
			clashNodeGroupsParent.enabled = NO;
			return;
		}
		NSArray *groups = (NSArray *)value;
		for (NSDictionary *group in groups) {
			NSString *name = [group objectForKey:@"name"];
			NSArray *members = [group objectForKey:@"members"];
			NSArray *tags = [group objectForKey:@"tags"];
			NSString *current = [group objectForKey:@"now"];
			if (![name isKindOfClass:[NSString class]] ||
			    ![members isKindOfClass:[NSArray class]] ||
			    ![tags isKindOfClass:[NSArray class]]) {
				continue;
			}
			NSMenu *submenu = [[NSMenu alloc] initWithTitle:name];
			[submenu setAutoenablesItems:NO];
			NSUInteger count = MIN(members.count, tags.count);
			for (NSUInteger i = 0; i < count; i++) {
				id member = [members objectAtIndex:i];
				id tag = [tags objectAtIndex:i];
				if (![member isKindOfClass:[NSString class]]) {
					continue;
				}
				NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:member action:@selector(trayMenuAction:) keyEquivalent:@""];
				item.target = clashNodeTrayTarget;
				item.tag = [tag integerValue];
				item.state = [member isEqualToString:current] ? NSControlStateValueOn : NSControlStateValueOff;
				[submenu addItem:item];
				[item release];
			}
			NSMenuItem *groupItem = [[NSMenuItem alloc] initWithTitle:name action:nil keyEquivalent:@""];
			groupItem.submenu = submenu;
			[clashNodeGroupsMenu addItem:groupItem];
			[groupItem release];
			[submenu release];
		}
		clashNodeGroupsParent.enabled = [clashNodeGroupsMenu numberOfItems] > 0;
	});
}

void clashnode_tray_set_image(const unsigned char *bytes, int length) {
	if (bytes == NULL || length <= 0) {
		return;
	}
	NSData *data = [[NSData alloc] initWithBytes:bytes length:(NSUInteger)length];
	dispatch_async(dispatch_get_main_queue(), ^{
		NSImage *image = [[NSImage alloc] initWithData:data];
		[data release];
		if (image == nil || clashNodeStatusItem == nil) {
			[image release];
			return;
		}
		NSSize pixelSize = [image size];
		if (pixelSize.height > 0) {
			CGFloat height = 22.0;
			CGFloat width = height * pixelSize.width / pixelSize.height;
			[image setSize:NSMakeSize(width, height)];
		}
		[image setTemplate:YES];
		clashNodeStatusItem.button.image = image;
		[image release];
	});
}

void clashnode_tray_set_title(int tag, const char *title) {
	if (title == NULL) {
		return;
	}
	char *copy = strdup(title);
	dispatch_async(dispatch_get_main_queue(), ^{
		NSMenuItem *item = clashNodeTrayMenu != nil ? [clashNodeTrayMenu itemWithTag:tag] : nil;
		if (item != nil) {
			item.title = [NSString stringWithUTF8String:copy];
		}
		free(copy);
	});
}

void clashnode_tray_set_checked(int tag, int checked) {
	dispatch_async(dispatch_get_main_queue(), ^{
		NSMenuItem *item = clashNodeTrayMenu != nil ? [clashNodeTrayMenu itemWithTag:tag] : nil;
		if (item != nil) {
			item.state = checked ? NSControlStateValueOn : NSControlStateValueOff;
		}
	});
}

void clashnode_tray_set_enabled(int tag, int enabled) {
	dispatch_async(dispatch_get_main_queue(), ^{
		NSMenuItem *item = clashNodeTrayMenu != nil ? [clashNodeTrayMenu itemWithTag:tag] : nil;
		if (item != nil) {
			item.enabled = enabled ? YES : NO;
		}
	});
}

void clashnode_tray_set_tooltip(const char *tooltip) {
	if (tooltip == NULL) {
		return;
	}
	char *copy = strdup(tooltip);
	dispatch_async(dispatch_get_main_queue(), ^{
		if (clashNodeStatusItem != nil) {
			clashNodeStatusItem.button.toolTip = [NSString stringWithUTF8String:copy];
		}
		free(copy);
	});
}
