(() => {
	const $id = (id) => document.getElementById(id);

	const HISTORY_KEY = "wzj.frontendHistory.v2";
	const HISTORY_MAX = 18;
	const SETTINGS_KEY = "wzj.settings.v1";
	const EVENTS_KEY = "wzj.events.v1";
	const POLL_KEY = "wzj.poll.v1";

	// ===== modal =====
	const modal = $id("modal");
	const modalBody = $id("modalBody");
	const modalCloseBtn = $id("modalCloseBtn");
	const modalOkBtn = $id("modalOkBtn");
	const modalActionBtn = $id("modalActionBtn");

	function openModal(message) {
		if (!modal || !modalBody) {
			alert(message || "");
			return;
		}
		modalBody.textContent = message || "";
		if (modalActionBtn) {
			modalActionBtn.style.display = "none";
			modalActionBtn.onclick = null;
		}
		modal.setAttribute("aria-hidden", "false");
	}

	function closeModal() {
		if (!modal) return;
		modal.setAttribute("aria-hidden", "true");
	}

	if (modal) {
		modal.addEventListener("click", (e) => {
			if (e.target === modal) closeModal();
		});
	}
	if (modalCloseBtn) modalCloseBtn.addEventListener("click", closeModal);
	if (modalOkBtn) modalOkBtn.addEventListener("click", closeModal);
	document.addEventListener("keydown", (e) => {
		if (e.key === "Escape") closeModal();
	});

	// ===== helpers =====
	async function safeReadJson(response) {
		try {
			return await response.json();
		} catch {
			return null;
		}
	}

	function escapeText(value) {
		return String(value).replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");
	}

	function normalizeLocation(input) {
		return String(input || "")
			.trim()
			.replaceAll("，", ",")
			.replace(/\s+/g, "");
	}

	function loadSettings() {
		try {
			const raw = localStorage.getItem(SETTINGS_KEY);
			if (!raw) return { defaultEmail: "", gpsLabels: [] };
			const parsed = JSON.parse(raw);
			return {
				defaultEmail: typeof parsed.defaultEmail === "string" ? parsed.defaultEmail : "",
				gpsLabels: Array.isArray(parsed.gpsLabels) ? parsed.gpsLabels : [],
			};
		} catch {
			return { defaultEmail: "", gpsLabels: [] };
		}
	}

	function saveSettings(settings) {
		try {
			localStorage.setItem(
				SETTINGS_KEY,
				JSON.stringify(settings || { defaultEmail: "", gpsLabels: [] })
			);
		} catch {
			// ignore
		}
	}

	async function syncFrontendSettingsFromServer() {
		try {
			const resp = await fetch("/api/frontendsettings", { method: "GET", cache: "no-store" });
			if (!resp.ok) return false;
			const data = await safeReadJson(resp);
			if (!data) return false;

			const merged = loadSettings();
			if (typeof data.defaultEmail === "string") merged.defaultEmail = data.defaultEmail;
			if (Array.isArray(data.gpsLabels)) {
				merged.gpsLabels = data.gpsLabels
					.map((x) => ({
						label: String(x && x.label ? x.label : "").trim(),
						location: String(x && x.location ? x.location : "").trim(),
					}))
					.filter((x) => x.label && x.location);
			}
			saveSettings(merged);
			return true;
		} catch {
			return false;
		}
	}

	async function saveFrontendSettingsToServer(settings) {
		try {
			const payload = {
				defaultEmail: String((settings && settings.defaultEmail) || ""),
				gpsLabels: Array.isArray(settings && settings.gpsLabels)
					? settings.gpsLabels.map((x) => ({
							label: String(x && x.label ? x.label : "").trim(),
							location: String(x && x.location ? x.location : "").trim(),
						}))
					: [],
			};
			const resp = await fetch("/api/frontendsettings", {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify(payload),
			});
			if (!resp.ok || !(await safeReadJson(resp))) return false;
			saveSettings(payload);
			return true;
		} catch {
			return false;
		}
	}

	function loadHistory() {
		try {
			const raw = localStorage.getItem(HISTORY_KEY);
			if (!raw) return { emailHistory: [], gpsHistory: [], lastOpenId: "" };
			const parsed = JSON.parse(raw);
			return {
				emailHistory: Array.isArray(parsed.emailHistory) ? parsed.emailHistory : [],
				gpsHistory: Array.isArray(parsed.gpsHistory) ? parsed.gpsHistory : [],
				lastOpenId: typeof parsed.lastOpenId === "string" ? parsed.lastOpenId : "",
			};
		} catch {
			return { emailHistory: [], gpsHistory: [], lastOpenId: "" };
		}
	}

	function saveHistory(history) {
		try {
			localStorage.setItem(
				HISTORY_KEY,
				JSON.stringify(history || { emailHistory: [], gpsHistory: [], lastOpenId: "" })
			);
		} catch {
			// ignore
		}
	}

	function rememberEmail(email) {
		const val = String(email || "").trim();
		if (!val) return;
		const history = loadHistory();
		history.emailHistory = [
			val,
			...history.emailHistory.filter((x) => String(x).trim() !== val),
		].slice(0, HISTORY_MAX);
		saveHistory(history);
	}

	function rememberLastOpenId(openId) {
		const val = String(openId || "").trim();
		if (!val) return;
		const history = loadHistory();
		history.lastOpenId = val;
		saveHistory(history);
	}

	function loadEvents() {
		try {
			const raw = localStorage.getItem(EVENTS_KEY);
			if (!raw) return [];
			const parsed = JSON.parse(raw);
			return Array.isArray(parsed) ? parsed : [];
		} catch {
			return [];
		}
	}

	function saveEvents(events) {
		try {
			localStorage.setItem(EVENTS_KEY, JSON.stringify((events || []).slice(0, 80)));
		} catch {
			// ignore
		}
	}

	function addEvent(evt) {
		const events = loadEvents();
		events.unshift({ ...(evt || {}), ts: Date.now() });
		saveEvents(events);
	}

	function formatTime(ts) {
		const d = new Date(ts);
		return d.toLocaleString("zh-CN", { hour12: false });
	}

	function toLocalDateKey(ts) {
		const d = new Date(ts);
		const y = d.getFullYear();
		const m = String(d.getMonth() + 1).padStart(2, "0");
		const day = String(d.getDate()).padStart(2, "0");
		return `${y}-${m}-${day}`;
	}

	function parseOpenIdFromText(text) {
		const raw = String(text || "").trim();
		if (!raw) return "";

		if (/^[0-9a-fA-F]{32}$/.test(raw)) return raw;

		try {
			const u = new URL(raw);
			const openId = u.searchParams.get("openid");
			if (openId && /^[0-9a-fA-F]{32}$/.test(openId)) return openId;
		} catch {
			// ignore
		}

		const m = raw.match(/[?&]openid=([0-9a-fA-F]{32})/i);
		if (m && m[1]) return m[1];

		const any = raw.match(/([0-9a-fA-F]{32})/);
		if (any && any[1]) return any[1];

		return raw;
	}

	// ===== polling multi-openId =====
	let pendingQrTimer = null;
	let pollNow = null;
	let pollGeneration = 0;
	let polling = false;
	let temporaryPollState = null;
	let monitoredOpenIds = [];
	let monitoredIndex = 0;

	// The first query and later polls can report the same activity. Use the
	// account and activity IDs for deduplication, never a timestamped URL.
	const shownQRs = new Set();
	const openedQRs = new Set();
	function showActiveQRs(openId, items, registered = false) {
		const links = items.filter((item) => item && item.signId && item.url);
		if (!links.length) return false;
		const events = loadEvents();
		const pending = [];
		let changed = false;
		for (const item of links) {
			const signId = String(item.signId);
			const courseId = String(item.courseId || "");
			const key = JSON.stringify([openId, courseId, signId]);
			if (!registered && shownQRs.has(key)) continue;
			let event = events.find((e) => e && e.type === "qr" && e.openId === openId &&
				String(e.signId) === signId && String(e.courseId || "") === courseId);
			if (!event) {
				window.wzjReminders?.qr(item);
				event = { type: "qr", openId, signId, courseId, url: item.url, ts: Date.now() };
				events.unshift(event);
				changed = true;
				// Preserve the automatic tab attempt even when this is the only
				// page open in the background. It must not claim the foreground popup.
				if (!openedQRs.has(key)) {
					openedQRs.add(key);
					try { window.open(item.url, "_blank", "noopener,noreferrer"); } catch { /* use button */ }
				}
			}
			if (!registered && document.hidden) continue;
			shownQRs.add(key);
			if (!registered && event.displayed) continue;
			event.displayed = true;
			changed = true;
			pending.push(item);
		}
		if (changed) saveEvents(events);
		if (!pending.length) return false;
		const account = openId.length > 10 ? openId.slice(0, 5) + "…" + openId.slice(-4) : "•••";
		openModal((registered ? "已加入监控池。" : "") + "账号 " + account +
			" 有 " + pending.length + " 项正在进行的扫码签到。\n请打开二维码页面，用微信扫一扫完成签到。");
		if (modalActionBtn) {
			modalActionBtn.style.display = "inline-flex";
			modalActionBtn.textContent = pending.length > 1 ? "打开第一项二维码" : "打开二维码页面";
			modalActionBtn.onclick = () => window.open(pending[0].url, "_blank", "noopener,noreferrer");
		}
		if (pending.length > 1 && modalBody) {
			for (const item of pending) {
				const link = document.createElement("a");
				link.href = item.url;
				link.target = "_blank";
				link.rel = "noopener noreferrer";
				link.textContent = "打开签到 " + item.signId;
				modalBody.append(document.createElement("br"), link);
			}
		}
		return true;
	}

	// The home panel counts active and paused registrations together.
	const monitorCount = $id("monitorList") ? null : $id("monitorCount");
	const pollHint = $id("pollHint");

	async function refreshMonitoredOpenIds(generation = pollGeneration) {
		try {
			const resp = await fetch("/openids", { cache: "no-store", signal: AbortSignal.timeout(8000) });
			if (!resp.ok) throw new Error("OpenID request failed");
			const data = await safeReadJson(resp);
			if (!Array.isArray(data && data.openIds)) throw new Error("Invalid OpenID list");
			if (generation !== pollGeneration) return null;
			const list = data.openIds.map((x) => String(x || "").trim()).filter(Boolean);
			monitoredOpenIds = list;
			if (monitorCount) monitorCount.textContent = String(list.length);
			return list;
		} catch {
			if (generation === pollGeneration && monitorCount) monitorCount.textContent = "—";
			return null;
		}
	}

	function savePollState(enabled) {
		try {
			localStorage.setItem(POLL_KEY, JSON.stringify({ enabled, changedAt: Date.now() }));
			temporaryPollState = null;
		} catch {
			temporaryPollState = { enabled };
		}
	}

	function loadPollState() {
		if (temporaryPollState) return temporaryPollState;
		try {
			const raw = localStorage.getItem(POLL_KEY);
			if (!raw) return { enabled: false };
			const p = JSON.parse(raw);
			return { enabled: !!(p && p.enabled) };
		} catch {
			return { enabled: false };
		}
	}

	function setPollHint() {
		const st = loadPollState();
		const status = $id("reminderStatus");
		if (status) status.textContent = st.enabled ? "已开启" : "未开启";
		if (!pollHint) return;
		const note = temporaryPollState ? " 浏览器未能保存设置，本次更改仅对当前页面有效。" : "";
		if (!st.enabled) {
			pollHint.textContent = "浏览器提醒已暂停。" + note;
			return;
		}
		const n = Array.isArray(monitoredOpenIds) ? monitoredOpenIds.length : 0;
		pollHint.textContent = (n ? `正在接收提醒：${n} 个 OpenID` : "提醒已开启，等待后台监控开始。") + note;
	}

	// The local timer follows the shared preference. Restarting a tab must
	// never publish a temporary pause to the other tabs.
	function stopPendingQrPoll() {
		pollGeneration++;
		polling = false;
		pollNow = null;
		if (pendingQrTimer) {
			clearInterval(pendingQrTimer);
			pendingQrTimer = null;
		}
		setPollHint();
	}

	function syncPollState(refresh = false) {
		const enabled = loadPollState().enabled;
		if (!enabled) {
			if (polling) {
				stopPendingQrPoll();
				window.wzjReminders?.stopQR();
			} else setPollHint();
		} else if (!polling || refresh) {
			startPendingQrPollAll();
		} else if (pollNow) {
			pollNow();
		}
	}

	async function startPendingQrPollAll() {
		stopPendingQrPoll();
		polling = true;
		const generation = pollGeneration;
		const list = await refreshMonitoredOpenIds(generation);
		if (generation !== pollGeneration || !loadPollState().enabled) return;
		setPollHint();

		let nextRefresh = Date.now() + 18000;
		let busy = false;
		pollNow = async () => {
			if (busy || generation !== pollGeneration || !loadPollState().enabled) return;
			busy = true;
			try {
				await pollOnce();
			} finally {
				busy = false;
			}
		};
		pendingQrTimer = setInterval(pollNow, 1200);
		pollNow();
		return list;

		async function pollOnce() {

			if (Date.now() >= nextRefresh) {
				nextRefresh = Date.now() + 18000;
				const fresh = await refreshMonitoredOpenIds();
				if (generation !== pollGeneration) return;
				setPollHint();
				if (!fresh) return;
			}

			if (!monitoredOpenIds || monitoredOpenIds.length === 0) return;
			const openId = monitoredOpenIds[monitoredIndex % monitoredOpenIds.length];
			monitoredIndex++;
			if (!openId) return;

			try {
				// 1) QR pending
				{
					const resp = await fetch("/pendingqr/" + encodeURIComponent(openId), {
						cache: "no-store", signal: AbortSignal.timeout(8000),
					});
					if (resp.ok) {
						const data = await safeReadJson(resp);
						if (generation !== pollGeneration || !loadPollState().enabled) return;
						if (data) showActiveQRs(openId, Array.isArray(data.activeQRs) ? data.activeQRs : [data]);
					}
				}

				// 2) Sign-in pending events (GPS/normal)
				{
					const resp = await fetch("/pendingevent/" + encodeURIComponent(openId), {
						cache: "no-store", signal: AbortSignal.timeout(8000),
					});
					if (resp.ok) {
						const data = await safeReadJson(resp);
						if (data && data.ok && data.type) {
							addEvent({
								type: String(data.type),
								mode: data.mode ? String(data.mode) : "",
								openId: data.openId ? String(data.openId) : openId,
								courseId: data.courseId,
								signId: data.signId,
								courseName: data.courseName ? String(data.courseName) : "",
								studentRank: data.studentRank,
								signRank: data.signRank,
							});
						}
					}
				}

				// 如果在历史页，顺便刷新
				if ($id("eventList")) renderEvents();
			} catch {
				// ignore
			}
		}
	}

	// ===== render: home =====
	function renderHomeStats() {
		const statTotalQr = $id("statTotalQr");
		const statLastQr = $id("statLastQr");
		const statTotalSubmit = $id("statTotalSubmit");
		const statLastSubmit = $id("statLastSubmit");
		const statChart = $id("statChart");
		const statChartLabels = $id("statChartLabels");
		if (!statTotalQr || !statChart || !statChartLabels) return;

		const events = loadEvents();
		const qrEvents = events.filter((e) => e && e.type === "qr" && typeof e.ts === "number");
		const gpsSigninEvents = events.filter(
			(e) =>
				e &&
				e.type === "signin" &&
				e.mode === "gps" &&
				typeof e.ts === "number"
		);
		// “累计提交 OpenID 次数”= 只统计 submit
		const submitEvents = events.filter((e) => e && e.type === "submit" && typeof e.ts === "number");
		// “签到提醒次数”= 二维码提醒 + GPS 签到成功
		const remindEvents = [...qrEvents, ...gpsSigninEvents].sort((a, b) => (b.ts || 0) - (a.ts || 0));

		statTotalQr.textContent = String(remindEvents.length);
		statTotalSubmit.textContent = String(submitEvents.length);
		statLastQr.textContent = remindEvents.length ? "最近一次：" + formatTime(remindEvents[0].ts) : "最近一次：—";
		statLastSubmit.textContent = submitEvents.length ? "最近一次：" + formatTime(submitEvents[0].ts) : "最近一次：—";

		const days = [];
		const now = new Date();
		now.setHours(0, 0, 0, 0);
		for (let i = 6; i >= 0; i--) days.push(new Date(now.getTime() - i * 86400000));

		const dayCount = new Map();
		for (const e of remindEvents) {
			const k = toLocalDateKey(e.ts);
			dayCount.set(k, (dayCount.get(k) || 0) + 1);
		}

		const counts = days.map((d) => dayCount.get(toLocalDateKey(d.getTime())) || 0);
		const max = Math.max(1, ...counts);
		const sum7 = counts.reduce((a, b) => a + b, 0);

		statChart.innerHTML = "";
		statChartLabels.innerHTML = "";

		if (sum7 === 0) {
			const empty = document.createElement("div");
			empty.className = "chartEmpty";
			empty.textContent = "近 7 天暂无签到提醒记录";
			statChart.appendChild(empty);
		}

		counts.forEach((c, idx) => {
			const bar = document.createElement("div");
			const h = c === 0 ? 8 : Math.round((c / max) * 78);
			bar.style.height = `${h}px`;
			bar.style.borderRadius = "12px";
			bar.style.border = "1px solid var(--border)";
			bar.style.background = c === 0 ? "rgba(234, 210, 215, 0.35)" : "rgba(200, 154, 166, 0.22)";
			bar.style.opacity = c === 0 ? "0.55" : "1";
			bar.title = `${toLocalDateKey(days[idx].getTime())}：${c} 次`;
			statChart.appendChild(bar);

			const lab = document.createElement("div");
			const mm = String(days[idx].getMonth() + 1).padStart(2, "0");
			const dd = String(days[idx].getDate()).padStart(2, "0");
			lab.textContent = `${mm}/${dd}`;
			statChartLabels.appendChild(lab);
		});
	}

	// ===== render: selectors/settings =====
	function renderSelectors() {
		const emailHistoryDatalist = $id("emailHistory");
		const gpsLabelSelect = $id("gpsLabelSelect");

		if (emailHistoryDatalist) {
			const history = loadHistory();
			emailHistoryDatalist.innerHTML = "";
			for (const email of history.emailHistory) {
				const opt = document.createElement("option");
				opt.value = String(email);
				emailHistoryDatalist.appendChild(opt);
			}
		}

		if (gpsLabelSelect) {
			const settings = loadSettings();
			gpsLabelSelect.innerHTML = "";
			const p2 = document.createElement("option");
			p2.value = "";
			p2.textContent = "— 选择标签 —";
			gpsLabelSelect.appendChild(p2);

			settings.gpsLabels.forEach((it, idx) => {
				const label = it && it.label ? String(it.label) : "";
				const location = it && it.location ? String(it.location) : "";
				if (!label || !location) return;
				const opt = document.createElement("option");
				opt.value = String(idx);
				opt.textContent = `${label}  ·  ${location}`;
				gpsLabelSelect.appendChild(opt);
			});
		}
	}

	function renderSettings() {
		const defaultEmailInput = $id("defaultEmail");
		const gpsLabelList = $id("gpsLabelList");
		if (!defaultEmailInput && !gpsLabelList) return;

		const settings = loadSettings();
		if (defaultEmailInput) defaultEmailInput.value = settings.defaultEmail || "";

		if (gpsLabelList) {
			gpsLabelList.innerHTML = "";
			settings.gpsLabels.forEach((it) => {
				const label = it && it.label ? String(it.label) : "";
				const location = it && it.location ? String(it.location) : "";
				if (!label || !location) return;
				const row = document.createElement("div");
				row.className = "badge";
				row.innerHTML = `<span class="dot"></span><span><strong>${escapeText(label)}</strong> <span class="mono">${escapeText(location)}</span></span>`;
				gpsLabelList.appendChild(row);
			});
		}
	}

	// ===== render: events/history =====
	function renderEvents() {
		const eventList = $id("eventList");
		if (!eventList) return;

		const events = loadEvents();
		eventList.innerHTML = "";
		if (!events.length) {
			const empty = document.createElement("div");
			empty.className = "hint";
			empty.textContent = "暂无历史记录。";
			eventList.appendChild(empty);
			return;
		}

		for (const e of events.slice(0, 40)) {
			const card = document.createElement("div");
			card.className = "card";
			card.style.padding = "14px";
			card.style.background = "rgba(255,255,255,0.76)";

			const when = formatTime(e.ts);

			if (e.type === "qr") {
				const url = String(e.url || "");
				const signId = escapeText(e.signId || "");
				const openId = escapeText(e.openId || "");
				card.innerHTML = `
					<div style="display:flex;justify-content:space-between;gap:10px;align-items:center">
						<div>
							<div style="font-weight:800">二维码签到提醒</div>
							<div class="hint" style="margin-top:4px">${when}${signId ? ` · signId: <span class="mono">${signId}</span>` : ""}</div>
						</div>
						<button class="pill primary" type="button">再次打开</button>
					</div>
					${openId ? `<div class="hint mono" style="margin-top:10px">openid: ${openId}</div>` : ""}
					<div class="hint mono" style="margin-top:10px">${escapeText(url)}</div>
				`;
				card
					.querySelector("button")
					.addEventListener("click", () => window.open(url, "_blank", "noopener,noreferrer"));
			} else if (e.type === "submit") {
				const openId = escapeText(e.openId || "");
				const gpsLabel = escapeText(e.gpsLabel || "");
				const checked = Number.isInteger(e.activeCount) && Number.isInteger(e.qrCount)
					? "登记时收到 " + e.activeCount + " 项签到，可打开的扫码签到 " + e.qrCount + " 项" : "";
				const loc = escapeText(e.location || "");
				const title = "提交 OpenID";
				card.innerHTML = `
					<div style="font-weight:800">${title}</div>
					<div class="hint" style="margin-top:4px">${when}</div>
					<div class="hint mono" style="margin-top:10px">openid: ${openId}</div>
					${checked ? `<div class="hint" style="margin-top:8px">${checked}</div>` : ""}
					${gpsLabel ? `<div class="hint" style="margin-top:6px">GPS 标签：<strong>${gpsLabel}</strong></div>` : ""}
					${loc ? `<div class="hint mono" style="margin-top:6px">GPS 坐标：${loc}</div>` : ""}
				`;
			} else if (e.type === "signin") {
				const openId = escapeText(e.openId || "");
				const mode = escapeText(e.mode || "");
				const courseName = escapeText(e.courseName || "");
				const courseId = e.courseId != null ? escapeText(e.courseId) : "";
				const signId = e.signId != null ? escapeText(e.signId) : "";
				const title = mode === "gps" ? "GPS 签到成功" : "普通签到成功";
				const rankLine =
					e.studentRank != null && e.signRank != null
						? `签到No.<span class="mono">${escapeText(e.signRank)}</span> · 你是第 <span class="mono">${escapeText(
								e.studentRank
							)}</span> 个`
						: "";
				card.innerHTML = `
					<div style="font-weight:800">${title}</div>
					<div class="hint" style="margin-top:4px">${when}${courseName ? ` · ${courseName}` : ""}</div>
					${openId ? `<div class="hint mono" style="margin-top:10px">openid: ${openId}</div>` : ""}
					${courseId || signId ? `<div class="hint" style="margin-top:6px">C${courseId || "?"} / S${signId || "?"}</div>` : ""}
					${rankLine ? `<div class="hint" style="margin-top:6px">${rankLine}</div>` : ""}
				`;
			} else {
				card.innerHTML = `<div style="font-weight:800">事件</div><div class="hint" style="margin-top:4px">${when}</div>`;
			}

			eventList.appendChild(card);
		}
	}

	// ===== submit page =====
	function wireSubmitPage() {
		const form = $id("submitForm");
		const submitBtn = $id("submitBtn");
		const statusText = $id("statusText");
		const statusDot = $id("statusDot");
		const gpsLabelSelect = $id("gpsLabelSelect");
		if (!form || !submitBtn) return;

		function setStatus(type, text) {
			if (statusText) statusText.textContent = text;
			if (!statusDot) return;
			statusDot.classList.remove("ok", "bad");
			if (type === "ok") statusDot.classList.add("ok");
			if (type === "bad") statusDot.classList.add("bad");
		}

		const openIdField = $id("inputOpenId");
		if (openIdField) {
			openIdField.addEventListener("paste", (e) => {
				const text = (e.clipboardData || window.clipboardData)?.getData("text") || "";
				const parsed = parseOpenIdFromText(text);
				if (parsed && parsed !== String(text || "").trim()) {
					e.preventDefault();
					openIdField.value = parsed;
					openIdField.dispatchEvent(new Event("input", { bubbles: true }));
				}
			});

			openIdField.addEventListener("blur", () => {
				openIdField.value = parseOpenIdFromText(openIdField.value);
			});
		}

		form.addEventListener("submit", async (event) => {
			event.preventDefault();

			const openId = parseOpenIdFromText(openIdField ? openIdField.value : "");
			if (openIdField) openIdField.value = openId;

			const settings = loadSettings();
			const email = String(settings.defaultEmail || "").trim();

			const labelIdx = gpsLabelSelect ? gpsLabelSelect.value : "";
			const labelItem = labelIdx ? settings.gpsLabels[Number(labelIdx)] : null;
			const gpsLabel = labelItem && labelItem.label ? String(labelItem.label) : "";
			const location = labelItem && labelItem.location ? String(labelItem.location) : "";

			if (openId.length !== 32) {
				setStatus("bad", "OpenID 必须为 32 位");
				openModal("OpenID 必须为 32 位，请检查后再提交。");
				return;
			}

			if (!email) {
				setStatus("bad", "请先设置默认邮箱");
				openModal("提交页已隐藏邮箱输入。请先到“设置”页保存默认邮箱，再回来提交。");
				return;
			}

			if (!labelIdx || !gpsLabel || !location) {
				setStatus("bad", "请选择 GPS 标签");
				openModal("请选择一个 GPS 标签（在“设置”页创建后可选）。");
				return;
			}

			const payload = { openId, value: email, location };
			const alertId = $id("renewalHint")?.dataset.alertId;

			submitBtn.disabled = true;
			submitBtn.textContent = "提交中...";
			setStatus("", "提交中…");

			try {
				const resp = await fetch("/register", {
					method: "POST",
					headers: { "Content-Type": "application/json" },
					body: JSON.stringify(payload),
				});

				const data = await safeReadJson(resp);
				const msg =
					(data && (data.message || data.error) ? String(data.message || data.error) : "") ||
					(resp.ok
						? "无法确认登记结果，请检查服务端版本与监控数量。"
						: "提交失败，请检查后端日志。");

				if (resp.ok && data && data.ok === true) {
					setStatus("ok", "已加入监控池");
					document.dispatchEvent(new CustomEvent("monitorregistered", { detail: alertId }));
					rememberEmail(email);
					rememberLastOpenId(openId);
					addEvent({
						type: "submit", openId, gpsLabel, location: normalizeLocation(location),
						activeCount: data.activeCount, qrCount: data.activeQRs?.length,
					});

					savePollState(true);
					startPendingQrPollAll();
					if (Array.isArray(data.activeQRs) && showActiveQRs(openId, data.activeQRs, true)) return;
				} else {
					setStatus("bad", "提交失败");
				}

				openModal(msg);
			} catch (err) {
				setStatus("bad", "网络错误");
				openModal(
					"提交失败，请检查网络或后端日志。错误信息：" +
						(err && err.message ? err.message : String(err))
				);
			} finally {
				submitBtn.disabled = false;
				submitBtn.textContent = "提交";
			}
		});
	}

	// ===== history page buttons =====
	function wireHistoryPage() {
		const startBtn = $id("remindStartPollBtn");
		const stopBtn = $id("remindStopPollBtn");

		if (startBtn) {
			startBtn.addEventListener("click", async () => {
				savePollState(true);
				const list = await startPendingQrPollAll();
				if (list === undefined) return;
				if (!list) return openModal("暂时无法读取监控池，页面会自动重试。");
				if (!list.length) return openModal("提醒已开启。请在主页继续监控或提交新账号。");
				openModal("浏览器提醒已开启，请保持页面打开。");
			});
		}

		if (stopBtn) {
			stopBtn.addEventListener("click", () => {
				savePollState(false);
				stopPendingQrPoll();
				window.wzjReminders?.stopQR();
				openModal("扫码提醒已暂停，账号失效和到期提醒仍会显示。");
			});
		}
	}

	// ===== settings page =====
	function wireSettingsPage() {
		if (!$id("saveDefaultEmailBtn")) return;
		const settingsButtons = [$id("saveDefaultEmailBtn"), $id("saveGpsLabelBtn")];
		function setBusy(busy) {
			for (const button of settingsButtons) button.disabled = busy;
		}
		async function persist(settings) {
			setBusy(true);
			const saved = await saveFrontendSettingsToServer(settings);
			setBusy(false);
			if (!saved) openModal("设置未保存。请检查服务连接和数据目录的写入权限，然后重试。");
			return saved;
		}

		const saveDefaultEmailBtn = $id("saveDefaultEmailBtn");
		const defaultEmailInput = $id("defaultEmail");
		if (saveDefaultEmailBtn && defaultEmailInput) {
			saveDefaultEmailBtn.addEventListener("click", async () => {
				const val = String(defaultEmailInput.value || "").trim();
				const settings = loadSettings();
				settings.defaultEmail = val;
				if (!(await persist(settings))) return;
				if (val) rememberEmail(val);
				renderAll();
				openModal("默认邮箱已保存。");
			});
		}

		const saveGpsLabelBtn = $id("saveGpsLabelBtn");
		const newGpsLabel = $id("newGpsLabel");
		const newGpsLocation = $id("newGpsLocation");
		if (saveGpsLabelBtn && newGpsLabel && newGpsLocation) {
			saveGpsLabelBtn.addEventListener("click", async () => {
				const label = String(newGpsLabel.value || "").trim();
				const location = normalizeLocation(newGpsLocation.value);
				if (!label) return openModal("标签名不能为空。");
				if (!location) return openModal("坐标不能为空。");

				const settings = loadSettings();
				const remaining = settings.gpsLabels.filter(
					(x) => String(x && x.label).trim() !== label
				);
				settings.gpsLabels = [{ label, location }, ...remaining].slice(0, HISTORY_MAX);
				if (!(await persist(settings))) return;
				renderAll();
				openModal("GPS 标签已保存。");
			});
		}

		const saveServerConfigBtn = $id("saveServerConfigBtn");
		const normalDelay = $id("normalDelay");
		const mailEnabled = $id("mailEnabled");
		const mailNotifyInvalid = $id("mailNotifyInvalid");
		mailEnabled.addEventListener("change", () => {
			mailNotifyInvalid.disabled = mailEnabled.value !== "on";
		});
		const mailHost = $id("mailHost");
		const mailPort = $id("mailPort");
		const mailUsername = $id("mailUsername");
		const mailFrom = $id("mailFrom");
		const mailPassword = $id("mailPassword");
		const mailPasswordHint = $id("mailPasswordHint");

		async function loadServerConfig() {
			if (!normalDelay || !mailEnabled) return;
			try {
				const resp = await fetch("/api/appconfig", { method: "GET", cache: "no-store" });
				if (!resp.ok) throw new Error("Cannot load settings");
				const data = await safeReadJson(resp);
				if (!data) throw new Error("Invalid settings");

				if (saveServerConfigBtn) saveServerConfigBtn.disabled = false;
				normalDelay.value = typeof data.normal_delay === "number" ? String(data.normal_delay) : "";
				if (mailEnabled) {
					mailEnabled.value = data.mail && data.mail.enabled ? "on" : "off";
					mailNotifyInvalid.checked = !!(data.mail && data.mail.notify_invalid);
					mailNotifyInvalid.disabled = mailEnabled.value !== "on";
				}
				if (mailHost) mailHost.value = String((data.mail && data.mail.host) || "");
				if (mailPort) mailPort.value = String((data.mail && data.mail.port) || "");
				if (mailUsername) mailUsername.value = String((data.mail && data.mail.username) || "");
				if (mailFrom) mailFrom.value = String((data.mail && data.mail.from) || "");

				if (mailPasswordHint) {
					mailPasswordHint.textContent = data.passwordSet
						? "已保存（为安全不回显）。留空表示不修改"
						: "未设置。留空表示不修改";
				}
			} catch {
				openModal("无法读取发信和延迟设置。请检查服务连接，刷新页面后再编辑。");
			}
		}

		if (saveServerConfigBtn) saveServerConfigBtn.disabled = true;
		loadServerConfig();
		setBusy(true);
		syncFrontendSettingsFromServer().then((ok) => {
			if (!ok) return openModal("无法读取已有设置。请检查服务连接，刷新页面后再编辑。");
			renderAll();
			setBusy(false);
		});

		if (saveServerConfigBtn) {
			saveServerConfigBtn.addEventListener("click", async () => {
				try {
					const delayVal = normalDelay ? Number(normalDelay.value || 0) : 0;
					if (!normalDelay.value.trim() || !Number.isInteger(delayVal) || delayVal < 0 || delayVal > 600) {
						openModal("延迟时间范围不合法（0-600 秒）。");
						return;
					}

					const portVal = mailPort && String(mailPort.value).trim() !== "" ? Number(mailPort.value) : 0;
					if (!Number.isInteger(portVal) || portVal < 0 || portVal > 65535) {
						openModal("邮件端口范围不合法（0-65535）。");
						return;
					}

					const payload = {
						normal_delay: delayVal,
						mail: {
							enabled: mailEnabled ? mailEnabled.value === "on" : false,
							notify_invalid: mailNotifyInvalid.checked,
							host: mailHost ? String(mailHost.value || "").trim() : "",
							port: portVal,
							username: mailUsername ? String(mailUsername.value || "").trim() : "",
							password: mailPassword ? String(mailPassword.value || "") : "",
							from: mailFrom ? String(mailFrom.value || "").trim() : "",
						},
					};

					const resp = await fetch("/api/appconfig", {
						method: "POST",
						headers: { "Content-Type": "application/json" },
						body: JSON.stringify(payload),
					});
					const data = await safeReadJson(resp);
					if (!resp.ok || !data) {
						openModal((data && data.error) || "保存失败。请检查输入。");
						return;
					}

					if (mailPassword) mailPassword.value = "";
					if (mailPasswordHint) {
						mailPasswordHint.textContent = data && data.passwordSet
							? "已保存（为安全不回显）。留空表示不修改"
							: "未设置。留空表示不修改";
					}
					openModal("服务端配置已保存，并已立即生效。\n（密码留空表示不修改已保存的密码）");
				} catch {
					openModal("保存失败：网络或服务异常。");
				}
			});
		}
	}

	function wireHelpButtons() {
		const quickNoticeBtn = $id("quickNoticeBtn");
		const copyNoticeBtn = $id("copyNoticeBtn");
		const noticeBox = $id("noticeBox");

		const helpText = () => Array.from(noticeBox.querySelectorAll("li"), (li, i) =>
			`${i + 1}. ${li.textContent.trim()}`
		).join("\n");
		if (quickNoticeBtn && noticeBox) quickNoticeBtn.addEventListener("click", () => openModal(helpText()));

		if (copyNoticeBtn && noticeBox) {
			copyNoticeBtn.addEventListener("click", async () => {
				try {
					await navigator.clipboard.writeText(helpText());
					openModal("已复制到剪贴板。");
				} catch {
					openModal("复制失败：浏览器不允许或不支持剪贴板 API。你可以手动选中文本复制。");
				}
			});
		}
	}

	function renderAll() {
		renderSelectors();
		renderSettings();
		renderEvents();
		renderHomeStats();
	}

	function markActiveNav() {
		const page = document.body.getAttribute("data-page") || "";
		document.querySelectorAll(".navbtn[data-page]").forEach((el) => {
			el.classList.toggle("active", el.getAttribute("data-page") === page);
		});
	}

	// ===== init =====
	markActiveNav();
	renderAll();
	wireSubmitPage();
	wireHistoryPage();
	wireSettingsPage();
	wireHelpButtons();

	if ($id("submitForm")) {
		syncFrontendSettingsFromServer().then((ok) => {
			if (ok) renderAll();
		});
	}
	document.addEventListener("monitoralertschanged", async () => {
		if (monitorCount || loadPollState().enabled) {
			await refreshMonitoredOpenIds();
			setPollHint();
		}
	});
	document.addEventListener("monitorschanged", () => {
		if (loadPollState().enabled) startPendingQrPollAll();
	});
	window.addEventListener("storage", (event) => {
		if (event.key !== POLL_KEY && event.key !== null) return;
		temporaryPollState = null;
		syncPollState(true);
	});
	document.addEventListener("visibilitychange", () => {
		if (!document.hidden) syncPollState();
	});
	window.addEventListener("pageshow", (event) => {
		if (event.persisted) syncPollState(true);
	});
	syncPollState();
	if (!polling && monitorCount) refreshMonitoredOpenIds();
})();
