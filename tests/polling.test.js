const assert = require("node:assert/strict");
const { readFileSync } = require("node:fs");
const path = require("node:path");
const { test } = require("node:test");
const vm = require("node:vm");

const source = readFileSync(path.join(__dirname, "../static/app.js"), "utf8");
const key = "wzj.poll.v1";
const flush = () => new Promise(resolve => setImmediate(resolve));

function historyTab(storage = new Map()) {
	const controls = Object.fromEntries([
		"pollHint", "remindStartPollBtn", "remindStopPollBtn",
	].map(id => [id, new EventTarget()]));
	const document = Object.assign(new EventTarget(), {
		hidden: false, body: { getAttribute: () => "history" },
		getElementById: id => controls[id] ?? null, querySelectorAll: () => [],
	});
	const timers = new Set();
	const writes = [];
	const received = [];
	let polls = 0;
	const window = Object.assign(new EventTarget(), {
		document, AbortSignal, alert() {}, open() {},
		localStorage: {
			getItem: k => storage.get(k) ?? null,
			setItem(k, v) {
				if (k === key) writes.push(JSON.parse(v).enabled);
				storage.set(k, v);
			},
		},
		setInterval(fn) { timers.add(fn); return fn; },
		clearInterval(fn) { timers.delete(fn); },
		wzjReminders: { qr: item => received.push(item.signId), stopQR() {} },
		async fetch(url) {
			let data = {};
			if (url === "/openids") data = { openIds: ["fake"] };
			if (url === "/pendingqr/fake") {
				polls++;
				data = { activeQRs: [{ courseId: 1, signId: 2, url: "/static/qr.html?sign=2&course=1" }] };
			}
			return { ok: true, json: async () => data };
		},
	});
	window.window = window;
	vm.runInNewContext(source, window, { filename: "app.js" });
	return {
		timers, writes, received,
		get polls() { return polls; },
		get hint() { return controls.pollHint.textContent; },
		async click(id) {
			controls[id].dispatchEvent(new Event("click"));
			await flush();
		},
		// Deliver the other tab's storage event separately from visibility changes.
		async sync() {
			window.dispatchEvent(Object.assign(new Event("storage"), { key, newValue: storage.get(key) }));
			await flush();
		},
		async hide(hidden) {
			document.hidden = hidden;
			document.dispatchEvent(new Event("visibilitychange"));
			await flush();
		},
	};
}

test("starting and pausing in one history tab updates another without writing back", async () => {
	const storage = new Map();
	const a = historyTab(storage);
	const b = historyTab(storage);
	await b.hide(true);
	await a.click("remindStartPollBtn");
	await b.sync();
	assert.equal(b.timers.size, 1);
	const polls = b.polls;
	await b.hide(false);
	assert.ok(b.polls > polls);
	assert.equal(b.timers.size, 1);
	assert.equal(b.hint, a.hint);
	await a.click("remindStopPollBtn");
	await b.sync();
	assert.equal(b.timers.size, 0);
	assert.equal(b.hint, a.hint);
	assert.deepEqual(a.writes, [true, false]);
	assert.deepEqual(b.writes, []);
});

test("opening an enabled page and returning after a missed storage event only read preferences", async () => {
	const storage = new Map([[key, JSON.stringify({ enabled: true })]]);
	const tab = historyTab(storage);
	await flush();
	assert.equal(tab.timers.size, 1);
	assert.deepEqual(tab.writes, []);
	await tab.hide(true);
	storage.set(key, JSON.stringify({ enabled: false }));
	await tab.hide(false);
	assert.equal(tab.timers.size, 0);
	assert.deepEqual(tab.writes, []);
});

test("a tab can receive and pause QR reminders even if browser storage is blocked", async () => {
	const blocked = () => { throw new Error("Storage unavailable"); };
	const tab = historyTab({ get: blocked, set: blocked });
	await tab.click("remindStartPollBtn");
	assert.deepEqual(tab.received, [2]);
	await tab.hide(true);
	await tab.hide(false);
	assert.equal(tab.timers.size, 1);
	await tab.click("remindStopPollBtn");
	assert.equal(tab.timers.size, 0);
});
