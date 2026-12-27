// Browser-only preferences. Notification permission belongs to this origin.
(() => {
	const prefsKey = "wzj.browserReminders.v1";
	const deliveredKey = "wzj.deliveredReminders.v1";
	const originalTitle = document.title;
	const flashBox = document.getElementById("flashTitleEnabled");
	const desktopBox = document.getElementById("desktopNotifyEnabled");
	const testButton = document.getElementById("testDesktopNotify");
	const status = document.getElementById("desktopNotifyStatus");
	const warning = document.getElementById("browserSettingsStatus");
	const labels = { qr: "扫码签到", invalid: "登录失效", expired: "登记到期" };

	function read(key) {
		try { return JSON.parse(localStorage.getItem(key)); } catch { return null; }
	}
	function preferences() {
		const saved = read(prefsKey);
		return { flash: saved?.flash !== false, desktop: saved?.desktop === true };
	}
	let prefs = preferences();
	let requesting = false;
	let steadyTitle = originalTitle;
	let flashing = null;
	let timer;

	function stopFlash() {
		clearInterval(timer);
		flashing = null;
		document.title = steadyTitle;
	}
	function flash(id, kind) {
		if (!prefs.flash || (!document.hidden && document.hasFocus())) return;
		if (flashing?.kind === "qr" && kind !== "qr") return;
		clearInterval(timer);
		flashing = { id, kind };
		const title = "【" + labels[kind] + "】" + originalTitle;
		document.title = title;
		timer = setInterval(() => {
			document.title = document.title === title ? originalTitle : title;
		}, 1000);
	}

	function availability() {
		if (!window.isSecureContext) return "请用 localhost、127.0.0.1 或 HTTPS 打开助手。";
		if (typeof Notification !== "function" || !Notification.requestPermission) return "此浏览器不支持桌面通知。";
		if (Notification.permission === "denied") return "通知已被拦截，请在地址栏的网站设置中允许通知。";
		return "";
	}

	function renderSettings(message = "") {
		if (!desktopBox) return;
		const blocked = availability();
		flashBox.checked = prefs.flash;
		desktopBox.disabled = requesting || !!blocked;
		desktopBox.checked = requesting || (prefs.desktop && !blocked && Notification.permission === "granted");
		testButton.disabled = requesting || !desktopBox.checked;
		status.textContent = blocked || message || (requesting ? "等待浏览器授权…" :
			desktopBox.checked ? "桌面通知已开启" : "桌面通知未开启");
	}

	function save(changes) {
		prefs = { ...prefs, ...changes };
		if (!prefs.flash) stopFlash();
		try {
			localStorage.setItem(prefsKey, JSON.stringify(prefs));
			warning.textContent = "";
		} catch {
			warning.textContent = "浏览器无法保存设置，本次更改仅对当前页面有效。";
		}
		renderSettings();
	}

	// Never request permission during page load or while processing an alert.
	flashBox?.addEventListener("change", () => save({ flash: flashBox.checked }));
	desktopBox?.addEventListener("change", async () => {
		if (!desktopBox.checked) return save({ desktop: false });
		if (availability()) return renderSettings();
		requesting = true;
		renderSettings();
		try {
			if (Notification.permission === "default") await Notification.requestPermission();
		} catch {
			requesting = false;
			renderSettings("无法申请通知权限，请检查浏览器设置。");
			return;
		}
		requesting = false;
		save({ desktop: Notification.permission === "granted" });
		if (!prefs.desktop) renderSettings("未获得通知权限，可以重新勾选。");
	});

	function send(tag, title, body, onClick) {
		if (!prefs.desktop || availability() || Notification.permission !== "granted") return;
		const failed = () => renderSettings("发送失败，请检查浏览器和系统通知设置。");
		try {
			const notice = new Notification(title, { body, tag: "wzj-" + tag, silent: true });
			notice.onclick = () => {
				notice.close();
				window.focus();
				stopFlash();
				onClick?.();
			};
			notice.onerror = failed;
		} catch { failed(); }
	}

	testButton?.addEventListener("click", () => {
		if (!prefs.desktop || availability() || Notification.permission !== "granted") {
			renderSettings("请重新勾选桌面通知并允许浏览器发送通知。");
			return;
		}
		renderSettings("已请求发送，若未看到请检查系统通知和勿扰模式。");
		send("test", "微助教签到助手", "这是一条静音测试通知。");
	});

	// Serialize the claim across tabs. Stable notification tags also keep
	// duplicate native notices from stacking in browsers without Web Locks.
	const handled = new Set();
	let unreadAccounts = new Set();
	let qrGeneration = 0;
	function remind(id, kind, open) {
		if (handled.has(id)) return;
		handled.add(id);
		const generation = qrGeneration;
		const deliver = () => {
			// The user may have paused reminders or dismissed this account
			// while another tab held the lock.
			if (kind === "qr" ? generation !== qrGeneration : !unreadAccounts.has(id)) return;
			const stored = read(deliveredKey);
			const ids = Array.isArray(stored) ? stored : [];
			if (ids.includes(id)) return;
			try { localStorage.setItem(deliveredKey, JSON.stringify([id, ...ids].slice(0, 200))); }
			catch { /* The in-memory set still prevents repeat polls in this tab. */ }
			flash(id, kind);
			const body = kind === "qr" ? "有正在进行的扫码签到，点击查看二维码。" : "账号已停止监控，点击返回助手重新登记。";
			send(id, "微助教 · " + labels[kind], body, open);
		};
		try {
			if (navigator.locks) {
				navigator.locks.request(deliveredKey, deliver).catch(deliver);
				return;
			}
		} catch { /* Storage restrictions can make the Web Locks API unavailable. */ }
		deliver();
	}

	window.wzjReminders = {
		qr({ courseId, signId }) {
			const query = new URLSearchParams({ sign: signId });
			if (courseId) query.set("course", courseId);
			remind("qr:" + query, "qr", () => window.open("/static/qr.html?" + query, "_blank", "noopener,noreferrer"));
		},
		accounts(items, seen) {
			const marker = items.some((a) => a.reason === "invalid") ? labels.invalid : labels.expired;
			steadyTitle = items.length ? "【" + marker + "】" + originalTitle : originalTitle;
			const unread = items.filter((a) => !seen.has(a.id));
			unreadAccounts = new Set(unread.map((a) => a.id));
			if (!flashing || (flashing.kind !== "qr" && !unreadAccounts.has(flashing.id))) {
				stopFlash();
			}
			for (const item of unread) remind(item.id, item.reason);
		},
		stopQR() {
			qrGeneration++;
			if (flashing?.kind === "qr") stopFlash();
		},
	};

	function onReturn() {
		if (!document.hidden) {
			stopFlash();
			renderSettings();
		}
	}
	document.addEventListener("visibilitychange", onReturn);
	window.addEventListener("focus", onReturn);
	window.addEventListener("storage", (event) => {
		if (event.key === prefsKey || event.key === null) {
			prefs = preferences();
			if (!prefs.flash) stopFlash();
			renderSettings();
		}
	});
	// Revocation through the address bar need not change window focus.
	// Browsers without permission change events still refresh on focus.
	if (desktopBox && navigator.permissions?.query) {
		navigator.permissions.query({ name: "notifications" }).then((permission) => {
			permission.onchange = () => renderSettings();
			renderSettings();
		}).catch(() => {});
	}
	renderSettings();
})();
