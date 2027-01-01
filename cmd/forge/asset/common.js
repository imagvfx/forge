"use strict";

window.printStatus = (s) => {
	const statusBar = document.getElementById("statusBar");
	statusBar.classList.remove("error");
	statusBar.textContent = s;
}

function printErrorStatus(e) {
	const statusBar = document.getElementById("statusBar");
	statusBar.classList.add("error");
	statusBar.textContent = e;
}

// confirmDialog shows a modal to confirm an action, and resolves to whether it is confirmed.
// It shows a link under the message, when given as {text, url}.
// Cancel has focus first, and the arrow keys move it between the buttons.
// A click on the backdrop cancels.
window.confirmDialog = ({ title, message, link, action }) => {
	return new Promise((resolve) => {
		const dlg = document.createElement("dialog");
		dlg.className = "confirmDialog";
		const titleEl = document.createElement("div");
		titleEl.className = "confirmTitle";
		titleEl.textContent = title;
		const messageEl = document.createElement("div");
		messageEl.className = "confirmMessage";
		messageEl.textContent = message;
		dlg.append(titleEl, messageEl);
		if (link) {
			const linkEl = document.createElement("a");
			linkEl.className = "confirmLink";
			linkEl.textContent = link.text;
			linkEl.href = link.url;
			dlg.append(linkEl);
		}
		const buttons = document.createElement("div");
		buttons.className = "confirmButtons";
		const cancel = document.createElement("button");
		cancel.className = "confirmCancel";
		cancel.textContent = "Cancel";
		cancel.onclick = () => dlg.close();
		const ok = document.createElement("button");
		ok.className = "confirmOK";
		ok.textContent = action;
		ok.onclick = () => dlg.close("ok");
		buttons.append(cancel, ok);
		dlg.append(buttons);
		dlg.addEventListener("keydown", (ev) => {
			if (ev.key === "ArrowLeft") {
				cancel.focus();
			}
			if (ev.key === "ArrowRight") {
				ok.focus();
			}
		});
		dlg.addEventListener("click", (ev) => {
			const r = dlg.getBoundingClientRect();
			if (ev.clientX < r.left || ev.clientX > r.right || ev.clientY < r.top || ev.clientY > r.bottom) {
				dlg.close();
			}
		});
		dlg.addEventListener("close", () => {
			dlg.remove();
			resolve(dlg.returnValue === "ok");
		});
		document.body.append(dlg);
		dlg.showModal();
		cancel.focus();
	});
}

// submitAPI sends the inputs of the form to its action.
// Only the last one is sent, when a form has inputs with the same name.
window.submitAPI = (form) => {
	const api = form.action;
	const data = Object.fromEntries(new FormData(form));
	const ondone = () => {
		location.reload();
	}
	postForge(api, data, ondone);
	return false;
}

// toFormData makes a FormData from the fields of data.
// A field with an array is added once for each item.
function toFormData(data) {
	const form = new FormData();
	for (const [name, value] of Object.entries(data)) {
		for (const v of [value].flat()) {
			form.append(name, v);
		}
	}
	return form;
}

// postForge posts data to the api, and calls ondone with the result when it succeeds.
// See toFormData for how data is sent.
// When it fails, it calls onfail with the error, which shows it in the status bar by default.
function postForge(api, data, ondone = () => {}, onfail = printErrorStatus) {
	const r = new XMLHttpRequest();
	r.open("post", api);
	r.send(toFormData(data));
	r.onerror = () => {
		onfail("network error occurred. please check whether the server is down.");
	}
	r.onload = () => {
		let j;
		try {
			j = JSON.parse(r.responseText);
		} catch {
			onfail(r.responseText || "invalid server response");
			return;
		}
		if (j.Err != "") {
			onfail(j.Err);
			return;
		}
		// j.Msg will be null, if it was an update operation.
		ondone(j.Msg);
	}
}
