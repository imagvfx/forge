"use strict";

function printStatus(s) {
	const statusBar = document.getElementById("statusBar");
	statusBar.classList.remove("error");
	statusBar.textContent = s;
}

function printErrorStatus(e) {
	const statusBar = document.getElementById("statusBar");
	statusBar.classList.add("error");
	statusBar.textContent = e;
}

function clearStatus() {
	printStatus("");
}

function submitAPI(form) {
	const api = form.action;
	const data = new FormData(form)
	postForge(api, data, function(_, err) {
		if (err) {
			printErrorStatus(err);
			return;
		}
		location.reload();
	})
	return false;
}

function postForge(api, data, handler) {
	const r = new XMLHttpRequest();
	r.open("post", api);
	r.send(data);
	r.onerror = function() {
		handler(null, "network error occurred. please check whether the server is down.");
	}
	r.onload = function() {
		let j;
		try {
			j = JSON.parse(r.responseText);
		} catch {
			handler(null, r.responseText || "invalid server response");
			return;
		}
		if (j.Err != "") {
			handler(null, j.Err);
			return;
		}
		// j.Msg will be null, if it was an update operation.
		handler(j.Msg, null);
	}
}
