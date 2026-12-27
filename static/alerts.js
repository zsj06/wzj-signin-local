// Server-side registration notices are independent of browser QR reminders.
(() => {
	const panel = document.getElementById("monitorAlerts");
	if (!panel) return;
	const originalTitle = document.title;
	const onQRPage = !!document.getElementById("qrcodeImage");
	panel.innerHTML = `
		<div class="alertDetails" role="alert" aria-atomic="true">
			<strong></strong>
			<div></div>
		</div>
		<div class="alertLinks">
			<button class="alertNext" type="button" hidden></button>
			<a href="/submit">重新登记</a>
			<button class="alertDismiss" type="button">关闭</button>
		</div>
		<span class="alertFailure" role="status"></span>
	`;
	const title = panel.querySelector("strong");
	const detail = panel.querySelector(".alertDetails div");
	const next = panel.querySelector(".alertNext");
	const dismiss = panel.querySelector(".alertDismiss");
	const failure = panel.querySelector(".alertFailure");
	const register = panel.querySelector("a");
	const input = document.getElementById("inputOpenId");
	const renewal = document.getElementById("renewalHint");
	function syncRenewal() {
		if (!renewal) return;
		const target = new URLSearchParams(location.hash.slice(1)).get("monitor-alert");
		const item = alerts.find((alert) => alert.id === target);
		renewal.hidden = !item;
		if (item) {
			renewal.querySelector("strong").textContent = item.account;
			renewal.dataset.alertId = item.id;
		} else {
			delete renewal.dataset.alertId;
			if (target) history.replaceState(null, "", "/submit");
		}
	}
	if (input) {
		renewal.querySelector("a").addEventListener("click", (event) => {
			event.preventDefault();
			history.replaceState(null, "", "/submit");
			syncRenewal();
		});
		register.addEventListener("click", (event) => {
			event.preventDefault();
			history.replaceState(null, "", register.href);
			syncRenewal();
			input.focus();
			input.select();
			input.scrollIntoView({ block: "center" });
		});
	}
	if (onQRPage) {
		register.target = "_blank";
		register.rel = "noopener noreferrer";
	}

	let alerts = [];
	let selected = "";
	let checking = false;
	let revision = 0;

	function show(index) {
		const item = alerts[index];
		panel.hidden = !item;
		const marker = alerts.some((a) => a.reason === "invalid") ? "登录失效" : "登记到期";
		document.title = item ? "【" + marker + "】" + originalTitle : originalTitle;
		selected = item ? item.id : "";
		failure.textContent = "";
		syncRenewal();
		if (!item) return;
		register.href = "/submit#monitor-alert=" + encodeURIComponent(item.id);
		const invalid = item.reason === "invalid";
		const time = new Date(item.at).toLocaleString("zh-CN", {
			month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit", hour12: false,
		});
		title.textContent = item.account + (invalid ? " · OpenID 登录已失效" : " · 监控登记已到期");
		const help = onQRPage
			? "这是账号提醒，当前二维码状态请看上方。"
			: invalid ? "请获取新的 OpenID 后重新登记。" : "如需继续监控，请重新登记。";
		detail.textContent = time + " 已停止监控。" + help;
		next.hidden = alerts.length < 2;
		next.textContent = `下一条 (${index + 1}/${alerts.length})`;
	}

	async function request(options) {
		const controller = new AbortController();
		const timeout = setTimeout(() => controller.abort(), 8000);
		try {
			const response = await fetch("/api/monitor-alerts", {
				cache: "no-store", signal: controller.signal, ...options,
			});
			if (!response.ok) throw new Error("Monitor alerts unavailable");
			return await response.json();
		} finally {
			clearTimeout(timeout);
		}
	}

	async function check() {
		if (checking || dismiss.disabled) return;
		checking = true;
		const mark = revision;
		try {
			const data = await request();
			if (mark !== revision || !Array.isArray(data.alerts)) return;
			const incoming = data.alerts.filter((a) => a && a.id && a.account &&
				(a.reason === "invalid" || a.reason === "expired") && Number.isFinite(a.at)
			).sort((a, b) => b.at - a.at);
			if (incoming.length === alerts.length && incoming.every((a, i) => a.id === alerts[i].id)) return;
			const added = incoming.some((item) => !alerts.some((a) => a.id === item.id));
			alerts = incoming;
			const target = input && new URLSearchParams(location.hash.slice(1)).get("monitor-alert");
			const current = target || (added ? null : selected);
			show(Math.max(0, alerts.findIndex((item) => item.id === current)));
			document.dispatchEvent(new Event("monitoralertschanged"));
		} catch {
			// Keep the last confirmed notice during transient outages.
		} finally {
			checking = false;
			if (mark !== revision) check();
		}
	}

	next.addEventListener("click", () => {
		show((alerts.findIndex((item) => item.id === selected) + 1) % alerts.length);
	});
	dismiss.addEventListener("click", () => acknowledge(selected));

	async function acknowledge(id) {
		if (!id || dismiss.disabled) return;
		next.disabled = dismiss.disabled = true;
		revision++;
		try {
			const data = await request({
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify({ id }),
			});
			if (!data.ok) throw new Error("Not acknowledged");
			alerts = alerts.filter((a) => a.id !== id);
			show(Math.max(0, alerts.findIndex((item) => item.id === selected)));
		} catch {
			failure.textContent = "暂时无法关闭，请稍后重试。";
		} finally {
			next.disabled = dismiss.disabled = false;
		}
	}

	document.addEventListener("monitorregistered", async (event) => {
		if (event.detail) await acknowledge(event.detail);
		revision++;
		check();
	});
	document.addEventListener("visibilitychange", () => {
		if (!document.hidden) check();
	});
	// Keep the tab title useful in the background. Browsers may throttle timers.
	setInterval(check, 5000);
	check();
})();
