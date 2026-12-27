const assert = require("node:assert/strict");
const { readFileSync } = require("node:fs");
const path = require("node:path");
const { test } = require("node:test");
const vm = require("node:vm");

const source = readFileSync(path.join(__dirname, "../static/notifications.js"), "utf8");
const activity = { courseId: 1, signId: 2, url: "/static/qr.html?sign=2&course=1" };
const invalid = { id: "alert-1", account: "12345…abcd", reason: "invalid" };

function browser(permission = "granted", storage = new Map(), locks) {
	const permissionStatus = {};
	const controls = Object.fromEntries([
		"flashTitleEnabled", "desktopNotifyEnabled", "desktopNotifyStatus",
		"testDesktopNotify", "browserSettingsStatus",
	].map(id => [id, new EventTarget()]));
	const timers = new Map();
	const sent = [];
	let requests = 0;
	class Notification extends EventTarget {
		static permission = "default";
		static async requestPermission() {
			requests++;
			return Notification.permission = permission;
		}
		constructor(title, options) {
			super();
			sent.push({ title, options });
		}
	}
	const document = Object.assign(new EventTarget(), {
		title: "主页", hidden: false, hasFocus: () => !document.hidden,
		getElementById: id => controls[id] ?? null,
	});
	const window = Object.assign(new EventTarget(), {
		document, Notification, isSecureContext: true,
		navigator: { locks, permissions: { query: async () => permissionStatus } }, URLSearchParams,
		localStorage: {
			getItem: key => storage.get(key) ?? null,
			setItem: (key, value) => storage.set(key, String(value)),
			removeItem: key => storage.delete(key),
		},
		setInterval(fn, ms) { timers.set(fn, ms); return fn; },
		clearInterval(fn) { timers.delete(fn); },
	});
	window.window = window;
	vm.runInNewContext(source, window, { filename: "notifications.js" });
	return {
		api: window.wzjReminders, controls, document, sent, timers,
		get requests() { return requests; },
		changePermission(state, emit = true) {
			Notification.permission = state;
			if (emit) permissionStatus.onchange();
		},
		hide(hidden) {
			document.hidden = hidden;
			document.dispatchEvent(new Event("visibilitychange"));
		},
		async toggle(id, checked) {
			controls[id].checked = checked;
			controls[id].dispatchEvent(new Event("change"));
			await new Promise(resolve => setImmediate(resolve));
		},
	};
}

test("a background QR changes the title once per second until the page is visible", () => {
	const b = browser();
	assert.equal(b.controls.flashTitleEnabled.checked, true);
	assert.equal(b.controls.desktopNotifyEnabled.checked, false);
	b.hide(true);
	b.api.qr(activity);
	assert.equal(b.requests, 0);
	assert.equal(b.sent.length, 0);
	assert.deepEqual([...b.timers.values()], [1000]);
	const [tick] = b.timers.keys();
	const first = b.document.title;
	assert.match(first, /扫码签到/);
	tick();
	assert.equal(b.document.title, "主页");
	tick();
	assert.equal(b.document.title, first);
	b.hide(false);
	assert.equal(b.document.title, "主页");
	assert.equal(b.timers.size, 0);
});

test("an expired account keeps a steady title marker after returning", () => {
	const b = browser();
	b.hide(true);
	b.api.accounts([{ ...invalid, reason: "expired" }], new Set());
	assert.equal(b.timers.size, 1);
	b.hide(false);
	assert.equal(b.timers.size, 0);
	assert.match(b.document.title, /到期.*主页/);
	b.api.accounts([], new Set());
	assert.equal(b.document.title, "主页");
});

test("desktop opt-in remains independent of flashing and sends each alert once", async () => {
	const b = browser();
	assert.equal(b.requests, 0);
	await b.toggle("flashTitleEnabled", false);
	await b.toggle("desktopNotifyEnabled", true);
	assert.equal(b.requests, 1);
	b.hide(true);
	const openId = "1234567890abcdef1234567890abcdef";
	for (let i = 0; i < 2; i++) {
		b.api.qr({ ...activity, openId });
		b.api.accounts([{ ...invalid, openId }], new Set());
	}
	assert.equal(b.sent.length, 2);
	assert.ok(b.sent.every(n => n.options.silent === true));
	assert.ok(!JSON.stringify(b.sent).includes(openId));
	assert.ok(!JSON.stringify(b.sent).includes(invalid.account));
	assert.equal(b.timers.size, 0);
	assert.match(b.document.title, /失效.*主页/);
});

test("denied permission leaves desktop alerts off and never prompts on events", async () => {
	const b = browser("denied");
	await b.toggle("desktopNotifyEnabled", true);
	b.hide(true);
	b.api.qr(activity);
	assert.equal(b.requests, 1);
	assert.equal(b.controls.desktopNotifyEnabled.checked, false);
	assert.equal(b.sent.length, 0);
});

test("two tabs sharing preferences issue one notification per activity", async () => {
	const storage = new Map();
	const a = browser("granted", storage);
	const b = browser("granted", storage);
	for (const tab of [a, b]) {
		await tab.toggle("desktopNotifyEnabled", true);
		tab.hide(true);
		tab.api.qr(activity);
		tab.api.accounts([invalid], new Set());
	}
	assert.equal(a.sent.length + b.sent.length, 2);
	assert.equal(a.timers.size + b.timers.size, 1);
});

test("paused or dismissed reminders cannot fire after waiting for a lock", async () => {
	const queued = [];
	const b = browser("granted", new Map(), { async request(key, fn) { queued.push(fn); } });
	await b.toggle("desktopNotifyEnabled", true);
	b.hide(true);
	b.api.qr(activity);
	b.api.accounts([invalid], new Set());
	b.api.stopQR();
	b.api.accounts([invalid], new Set([invalid.id]));
	assert.equal(queued.length, 2);
	for (const deliver of queued) deliver();
	assert.equal(b.timers.size, 0);
	assert.equal(b.sent.length, 0);
});

test("revoking permission updates the settings without needing a focus event", async () => {
	const b = browser();
	await b.toggle("desktopNotifyEnabled", true);
	assert.equal(b.controls.testDesktopNotify.disabled, false);
	b.changePermission("denied");
	assert.equal(b.controls.desktopNotifyEnabled.checked, false);
	assert.equal(b.controls.testDesktopNotify.disabled, true);
	assert.match(b.controls.desktopNotifyStatus.textContent, /拦截/);
	b.changePermission("granted");
	assert.equal(b.controls.testDesktopNotify.disabled, false);
	assert.equal(b.sent.length, 0);
});

test("test notification rechecks permission if the browser missed the change event", async () => {
	const b = browser();
	await b.toggle("desktopNotifyEnabled", true);
	b.changePermission("default", false);
	b.controls.testDesktopNotify.dispatchEvent(new Event("click"));
	assert.equal(b.sent.length, 0);
	assert.equal(b.controls.testDesktopNotify.disabled, true);
	assert.match(b.controls.desktopNotifyStatus.textContent, /重新勾选/);
});
