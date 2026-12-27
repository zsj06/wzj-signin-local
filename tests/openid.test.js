const assert = require("node:assert/strict");
const { readFileSync } = require("node:fs");
const path = require("node:path");
const { test } = require("node:test");
const vm = require("node:vm");

const source = readFileSync(path.join(__dirname, "../static/app.js"), "utf8");
const id = "0123456789ABCDEF".repeat(2);
const other = "b".repeat(32);
const url = "https://example.invalid/";

async function submit(text) {
	const posted = [];
	const messages = [];
	const controls = {
		submitForm: new EventTarget(), inputOpenId: new EventTarget(), submitBtn: {},
		gpsLabelSelect: { value: "0", appendChild() {} },
	};
	const settings = JSON.stringify({
		defaultEmail: "demo@example.invalid", gpsLabels: [{ label: "demo", location: "1,2" }],
	});
	const window = Object.assign(new EventTarget(), {
		Event, URLSearchParams, URL,
		document: Object.assign(new EventTarget(), {
			getElementById: key => controls[key] ?? null, createElement: () => ({}),
		}),
		localStorage: { getItem: key => key === "wzj.settings.v1" ? settings : null },
		alert: message => messages.push(message),
		async fetch(path, options) {
			if (path === "/register") posted.push(JSON.parse(options.body).openId);
			// Stop before polling. Only the submitted payload matters here.
			return { ok: false, json: async () => ({ error: "test" }) };
		},
	});
	window.window = window;
	vm.runInNewContext(source, window, { filename: "app.js" });

	const input = controls.inputOpenId;
	const paste = Object.assign(new Event("paste", { cancelable: true }), {
		clipboardData: { getData: () => text },
	});
	if (input.dispatchEvent(paste)) input.value = text;
	input.dispatchEvent(new Event("blur"));
	controls.submitForm.dispatchEvent(new Event("submit"));
	await new Promise(resolve => setImmediate(resolve));
	return { posted, messages };
}

test("registration extracts the complete OpenID from a value, URL or hash route", async () => {
	for (const text of [
		id, url + "?openid=" + id, url + "?other=" + other + "&openid=" + id + "&course=1#end",
		url + "#/app?openId=" + id, url + "?openid=%30" + id.slice(1),
	]) {
		assert.deepEqual((await submit(text)).posted, [id], text);
	}
});

test("unrelated parameters, empty values and truncated IDs never reach registration", async () => {
	for (const text of [
		url + "?openid=", url + "?token=" + other, url + "?openid=123&other=" + other,
		url + "?openid=" + id + "0", id + "0", id.slice(1), url + "#/app?xopenid=" + id,
	]) {
		const result = await submit(text);
		assert.deepEqual(result.posted, [], text);
		assert.match(result.messages[0], /OpenID/);
	}
});
