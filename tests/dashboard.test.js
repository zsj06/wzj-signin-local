const assert = require("node:assert/strict");
const { readFileSync } = require("node:fs");
const path = require("node:path");
const { test } = require("node:test");
const vm = require("node:vm");

const source = readFileSync(path.join(__dirname, "../static/app.js"), "utf8");

test("overview follows local activity, masks accounts and counts only QR and GPS in the chart", () => {
	const controls = Object.fromEntries([
		"statChart", "statChartLabels", "statTotalSubmit", "statLastSubmit", "statTotalQr",
		"statLastQr", "today", "recentEvents", "gettingStarted",
	].map(id => [id, {
		children: [],
		set innerHTML(html) { this.html = html; this.children = []; },
		appendChild(child) { this.children.push(child); },
	}]));
	const key = "wzj.events.v1";
	const events = [];
	const window = Object.assign(new EventTarget(), {
		document: Object.assign(new EventTarget(), {
			getElementById: id => controls[id] ?? null,
			createElement: () => ({ style: {}, dataset: {}, setAttribute() {} }),
		}),
		localStorage: { getItem: k => k === key ? JSON.stringify(events) : null },
		setTimeout() {}, clearTimeout() {},
	});
	window.window = window;
	vm.runInNewContext(source, window, { filename: "app.js" });
	assert.equal(controls.gettingStarted.hidden, false);
	assert.equal(controls.statTotalQr.textContent, "0");

	const openId = "abcde" + "1".repeat(23) + "2345";
	const ts = Date.now();
	events.push(
		{ type: "submit", openId, ts },
		{ type: "qr", openId, ts },
		{ type: "signin", mode: "gps", ts },
		{ type: "signin", mode: "normal", ts },
		{ type: "qr", ts: ts - 10 * 86400000 },
	);
	window.dispatchEvent(Object.assign(new Event("storage"), { key }));
	assert.equal(controls.gettingStarted.hidden, true);
	assert.equal(controls.statTotalSubmit.textContent, "1");
	assert.equal(controls.statTotalQr.textContent, "3");
	assert.equal(controls.statChart.children.length, 7);
	assert.equal(controls.statChart.children.at(-1).dataset.count, 2);
	assert.equal(controls.recentEvents.html.includes(openId), false);
	assert.match(controls.recentEvents.html, /abcde…2345/);
	assert.equal(controls.recentEvents.html.match(/<li>/g).length, 4);
});
