(() => {
	const $ = (id) => document.getElementById(id);
	const list = $("monitorList");
	const template = $("monitorRow");
	const dialog = $("removeMonitorDialog");
	const refresh = $("monitorRefresh");
	const notice = $("monitorNotice");
	const error = $("monitorError");
	const rows = new Map();
	let loading = null;
	let saving = false;
	let refreshPending = false;
	let loaded = false;
	let noticeTimer;

	function mask(id) {
		return id.length > 10 ? id.slice(0, 5) + "…" + id.slice(-4) : "•••" + id.slice(-2);
	}

	function timeLeft(seconds) {
		const h = Math.floor(seconds / 3600);
		const m = Math.floor((seconds % 3600) / 60);
		return [h, m, seconds % 60].map((n) => String(n).padStart(2, "0")).join(":");
	}

	function updateCountdowns() {
		if (!loaded) return;
		let active = 0;
		let paused = 0;
		const now = Date.now();
		for (const row of rows.values()) {
			const remaining = Math.max(0, Math.ceil((row.end - now) / 1000));
			const expired = remaining === 0;
			if (!expired) {
				if (row.paused) paused++;
				else active++;
			}
			row.clock.textContent = remaining === Infinity ? "无期限" : timeLeft(remaining);
			const fraction = Math.min(1, remaining / (4 * 60 * 60));
			row.track.style.setProperty("--remaining", Math.round(100 * fraction) + "%");
			const status = expired ? "expired" : row.paused ? "paused" : "active";
			if (row.el.dataset.state !== status) {
				row.el.dataset.state = status;
				row.state.textContent = expired ? "已过期" : row.paused ? "已暂停" : "监控中";
				row.toggle.querySelector("span").textContent = row.paused ? "继续" : "暂停";
			}
			row.toggle.disabled = row.remove.disabled = expired || saving;
		}
		$("monitorCount").textContent = active;
		$("pausedCount").textContent = paused;
	}

	function createRow(id) {
		const el = template.content.firstElementChild.cloneNode(true);
		const toggle = el.querySelector(".toggleMonitor");
		const remove = el.querySelector(".removeMonitor");
		const row = {
			el, toggle, remove,
			state: el.querySelector(".monitorState"),
			clock: el.querySelector(".monitorTime strong"),
			track: el.querySelector(".track"),
		};
		el.querySelector(".monitorId").textContent = mask(id);
		toggle.addEventListener("click", () => change(id, row.paused ? "resume" : "pause"));
		remove.addEventListener("click", () => {
			dialog.querySelector("strong").textContent = mask(id);
			dialog.returnValue = "cancel";
			dialog.onclose = () => {
				if (dialog.returnValue === "remove") change(id, "remove");
			};
			dialog.showModal();
		});
		list.appendChild(el);
		rows.set(id, row);
		return row;
	}

	function reconcile(monitors) {
		const ids = new Set(monitors.map((item) => item.openId));
		for (const [id, row] of rows) {
			if (ids.has(id)) continue;
			row.el.remove();
			rows.delete(id);
		}
		const now = Date.now();
		for (const { openId, paused, remainingSeconds } of monitors) {
			const row = rows.get(openId) || createRow(openId);
			row.paused = paused;
			row.end = remainingSeconds === -1 ? Infinity : now + 1000 * remainingSeconds;
		}
		loaded = true;
		$("monitorEmpty").hidden = rows.size !== 0;
		updateCountdowns();
	}

	async function reload() {
		if (saving || loading || dialog.open) return;
		refreshPending = false;
		const request = new AbortController();
		loading = request;
		refresh.disabled = true;
		const timeout = setTimeout(() => request.abort(), 10000);
		try {
			const response = await fetch("/api/monitors", { cache: "no-store", signal: request.signal });
			if (!response.ok) throw new Error();
			const data = await response.json();
			if (loading !== request) return;
			if (!Array.isArray(data.monitors) || !data.monitors.every((m) =>
				m && typeof m.openId === "string" && typeof m.paused === "boolean" &&
				Number.isInteger(m.remainingSeconds) && m.remainingSeconds >= -1
			)) throw new Error();
			reconcile(data.monitors);
			error.textContent = "";
		} catch {
			if (loading === request) {
				error.textContent = loaded ? "刷新失败，当前显示上次的结果。请稍后重试。" : "无法读取账号，请检查服务连接并刷新。";
			}
		} finally {
			clearTimeout(timeout);
			if (loading === request) {
				loading = null;
				refresh.disabled = false;
				if (!noticeTimer) notice.textContent = "";
				if (refreshPending) reload();
			}
		}
	}

	async function change(openId, action) {
		if (saving) return;
		if (loading) loading.abort();
		loading = null;
		saving = refresh.disabled = true;
		updateCountdowns();
		clearTimeout(noticeTimer);
		noticeTimer = null;
		notice.textContent = "正在更新…";
		error.textContent = "";
		const request = new AbortController();
		const timeout = setTimeout(() => request.abort(), 10000);
		try {
			const response = await fetch("/api/monitors", {
				method: "POST",
				signal: request.signal,
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify({ openId, action }),
			});
			const data = await response.json();
			if (!response.ok || !data.ok) {
				error.textContent = data.error || "操作失败，请刷新后重试。";
				return;
			}
			if (action === "remove") {
				rows.get(openId).el.remove();
				rows.delete(openId);
				$("monitorEmpty").hidden = rows.size !== 0;
			} else {
				rows.get(openId).paused = action === "pause";
			}
			const verb = { pause: "已暂停", resume: "已恢复", remove: "已移除" }[action];
			notice.textContent = mask(openId) + " " + verb;
			noticeTimer = setTimeout(() => {
				notice.textContent = "";
				noticeTimer = null;
			}, 3500);
			document.dispatchEvent(new Event("monitorschanged"));
		} catch {
			error.textContent = "无法确认操作结果，请检查连接并刷新列表。";
		} finally {
			clearTimeout(timeout);
			saving = refresh.disabled = false;
			updateCountdowns();
			if (error.textContent) notice.textContent = "";
			else reload();
		}
	}

	document.addEventListener("monitoralertschanged", () => {
		refreshPending = true;
		reload();
	});
	dialog.addEventListener("close", () => {
		if (refreshPending) reload();
	});
	refresh.addEventListener("click", reload);
	document.addEventListener("visibilitychange", () => {
		if (!document.hidden) reload();
	});
	setInterval(updateCountdowns, 1000);
	setInterval(() => {
		if (!document.hidden) reload();
	}, 30000);
	reload();
})();
