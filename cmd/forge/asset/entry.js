"use strict";

window.onload = function() {
	let mousedownInPropertyPopup = false;
	document.onmousedown = function(event) {
		mousedownInPropertyPopup = event.target.closest("#updatePropertyPopup") != null;
	}
	document.onclick = function(event) {
		const startedInPropertyPopup = mousedownInPropertyPopup;
		mousedownInPropertyPopup = false;
		const inEditMode = document.querySelector(".subEntryArea").classList.contains("editMode");
		if (event.target.closest("dialog")) {
			return;
		}
		if (event.target.classList.contains("copyCurrentPathButton")) {
			const dirEntry = event.target.closest(".dirEntry");
			const ptxt = dirEntry.dataset.entryPath;
			const succeeded = function() {
				printStatus("entry path copied: " + ptxt);
			}
			const failed = function() {
				printStatus("failed to copy entry path");
			}
			navigator.clipboard.writeText(ptxt).then(succeeded, failed);
			return;
		}
		if (event.target.classList.contains("pathText")) {
			const p = event.target;
			let ptxt = p.textContent;
			const main = document.querySelector(".main");
			if (ptxt.startsWith(main.dataset.copyPathRemapFrom)) {
				ptxt = ptxt.replace(main.dataset.copyPathRemapFrom, main.dataset.copyPathRemapTo);
			}
			const succeeded = function() {
				printStatus("path copied: " + ptxt);
			}
			const failed = function() {
				printStatus("failed to copy path");
			}
			navigator.clipboard.writeText(ptxt).then(succeeded, failed);
			return;
		}
		if (event.target.classList.contains("searchLink")) {
			goSearch(event.target.dataset.searchQuery);
			return;
		}
		if (event.target.classList.contains("tagLink")) {
			const t = event.target;
			const tag = t.dataset.tagName + "=" + t.dataset.tagValue;
			const path = document.querySelector("#searchArea").dataset.searchFrom;
			const url = new URL(window.location.href);
			url.pathname = path;
			let in_search = false;
			if (url.searchParams.get("search")) {
				in_search = true;
			}
			if (event.altKey || event.metaKey || !in_search) {
				url.searchParams.set("search", tag);
				window.location.href = url.toString();
				return;
			}
			let already_exists = false;
			let query = url.searchParams.get("search");
			if (url.searchParams.get("search_query")) {
				// legacy url
				query = url.searchParams.get("search_query");
			}
			for (const q of query.split(" ")) {
				if (q == tag) {
					already_exists = true;
					break;
				}
			}
			if (!already_exists) {
				query += " " + tag
			}
			url.searchParams.set("search", query)
			window.location.href = url.toString();
			return;
		}
		if (event.target.id == "infoHistoryLink") {
			const t = event.target;
			const info = t.closest(".info");
			const url = new URL("/logs", window.location.origin);
			url.searchParams.set("path", info.dataset.entryPath);
			url.searchParams.set("category", info.dataset.category);
			url.searchParams.set("name", info.dataset.name);
			window.location.href = url.toString();
			return;
		}
		if (event.target.classList.contains("keyshotLink") || event.target.classList.contains("assetLink")) {
			const kind = event.target.classList.contains("keyshotLink") ? "keyshot" : "asset";
			const query = kind + "=" + event.target.dataset.entryPath;
			const path = document.querySelector("#searchArea").dataset.searchFrom;
			const url = new URL(path, window.location.origin);
			url.searchParams.set("search", query);
			window.location.href = url.toString();
			return;
		}
		const hideBtn = event.target.closest("#sideMenuHideButton");
		if (hideBtn) {
			const left = hideBtn.closest(".left");
			const content = left.querySelector("#sideMenuContent");
			const hidden = left.classList.contains("hideSideMenu")
			if (hidden) {
				left.classList.remove("hideSideMenu");
			} else {
				left.classList.add("hideSideMenu");
			}
			let hide = "1"
			if (hidden) {
				hide = "0"
			}
			const data = new FormData();
			data.append("update_entry_page_hide_side_menu", 1);
			data.append("hide", hide);
			postForge("/api/update-user-setting", data, function(_, err) {
				if (err) {
					printErrorStatus(err);
					return;
				}
			});
			return;
		}
		const counter = event.target.closest(".statusCounter");
		if (counter) {
			if (counter.classList.contains("sub")) {
				// not supported yet
				return;
			}
			const summary = counter.closest(".statusSummary");
			const group = counter.closest(".statusGroup");
			const oldGroup = summary.querySelector(".selected.statusGroup");
			if (oldGroup != null && oldGroup != group) {
				const sels = oldGroup.querySelectorAll(".selected.statusCounter");
				for (const s of sels) {
					s.classList.remove("selected");
				}
				oldGroup.classList.remove("selected");
			}
			const selected = counter.classList.contains("selected");
			const oldSelection = group.querySelectorAll(".selected.statusCounter");
			if (!event.shiftKey) {
				const sels = group.querySelectorAll(".selected.statusCounter");
				for (const s of sels) {
					s.classList.remove("selected");
				}
			}
			if (oldSelection.length != 1) {
				counter.classList.add("selected");
			} else if (!selected) {
				counter.classList.add("selected");
			} else {
				counter.classList.remove("selected")
			}
			if (group.querySelector(".selected.statusCounter")) {
				group.classList.add("selected");
			} else {
				group.classList.remove("selected");
			}
			if (group.classList.contains("selected")) {
				summary.classList.add("activated");
			} else {
				summary.classList.remove("activated");
			}
			let showType = "";
			if (group.classList.contains("selected")) {
				showType = group.dataset.entryType;
			}
			const showStatus = [];
			for (const s of summary.querySelectorAll(".selected.statusCounter")) {
				showStatus.push(s.dataset.status);
			}
			let hadSelectedEntries = false;
			if (document.querySelector(".subEntry.selected")) {
				hadSelectedEntries = true;
			}
			const entType = group.dataset.entryType;
			const forTypes = document.querySelectorAll(".subEntryListForType");
			for (const forType of forTypes) {
				const typ = forType.dataset.entryType;
				for (const ent of forType.querySelectorAll(".subEntry")) {
					if (!summary.classList.contains("activated")) {
						ent.classList.remove("hidden");
						continue;
					}
					if (typ != showType) {
						ent.classList.add("hidden");
						ent.classList.remove("selected");
						continue;
					}
					const dot = ent.querySelector(".statusDot");
					const status = dot.dataset.value;
					if (!showStatus.includes(status)) {
						ent.classList.add("hidden");
						ent.classList.remove("selected");
						continue;
					}
					ent.classList.remove("hidden");
				}
				// also handle containers when user set 'group by' option.
				let nTotal = 0;
				for (const cnt of forType.querySelectorAll(".subEntryListContainer")) {
					let n = 0;
					for (const ent of cnt.querySelectorAll(".subEntry")) {
						if (!ent.classList.contains("hidden")) {
							n++;
							nTotal++;
						}
					}
					const count = cnt.querySelector(".subEntryListFromCount");
					if (count) {
						count.innerText = "(" + String(n) + ")";
					}
					if (n == 0) {
						cnt.classList.add("hidden");
					} else {
						cnt.classList.remove("hidden");
					}
				}
				const bar = forType.querySelector(".subEntryTypeBar");
				const typeCount = bar.querySelector(".subEntryTypeCount");
				if (typeCount) {
					typeCount.innerText = "(" + String(nTotal) + ")";
				}
				if (nTotal == 0) {
					bar.style.display = "none";
				} else {
					bar.style.removeProperty("display");
				}
			}
			if (hadSelectedEntries) {
				printSelectionStatus();
			}
			return;
		}
		const options = event.target.closest(".subEntryListOptions");
		if (options) {
			let opt = event.target.closest(".subEntryListOption.viewOption");
			if (opt) {
				if (opt.dataset.value != "thumbnail") {
					opt.dataset.value = "thumbnail";
				} else {
					opt.dataset.value = "";
				}
				for (const ent of document.querySelectorAll(".subEntry")) {
					if (opt.dataset.value == "thumbnail") {
						ent.classList.remove("expanded");
					} else {
						ent.classList.add("expanded");
					}
				}
				const area = event.target.closest(".subEntryArea");
				area.dataset.view = opt.dataset.value;
				const data = new FormData();
				data.append("update_search_view", "1");
				data.append("view", opt.dataset.value);
				postForge("/api/update-user-setting", data, function(_, err) {
					if (err) {
						printErrorStatus(err);
						return;
					}
				});
				return;
			}
			opt = event.target.closest(".subEntryListOption.editModeOption");
			if (opt) {
				const subEntArea = document.querySelector(".subEntryArea");
				if (subEntArea.classList.contains("editMode")) {
					subEntArea.classList.remove("editMode");
					removeClass(subEntArea, "lastClicked");
					removeClass(subEntArea, "temporary");
					removeClass(subEntArea, "selected");
					printStatus("normal mode");
				} else {
					subEntArea.classList.add("editMode");
					printStatus("edit mode");
				}
				return;
			}
			opt = event.target.closest(".subEntryListOption.expandPropertyOption");
			if (opt) {
				const subEntArea = document.querySelector(".subEntryArea");
				if (opt.dataset.expand == "true") {
					subEntArea.classList.remove("expandProperty");
					opt.dataset.expand = "false";
				} else {
					subEntArea.classList.add("expandProperty");
					opt.dataset.expand = "true";
				}
				const data = new FormData();
				data.append("update_entry_page_expand_property", "1");
				data.append("expand", opt.dataset.expand);
				postForge("/api/update-user-setting", data, function(_, err) {
					if (err) {
						printErrorStatus(err);
						return;
					}
				});
				return;
			}
			opt = event.target.closest(".subEntryListOption.deleteEntryOption");
			if (opt) {
				const selEnts = selectedEntries();
				if (selEnts.length == 0) {
					printErrorStatus("no sub-entry selected");
					return;
				}
				const paths = [];
				for (const ent of selEnts) {
					paths.push(ent.dataset.entryPath);
				}
				openDeleteEntryDialog(paths);
				return;
			}
		}
		const show_hidden = event.target.closest(".showHiddenProperty");
		if (show_hidden) {
			const bottom = document.querySelector(".dirEntryBottom");
			if (bottom.dataset.showHidden == "") {
				bottom.dataset.showHidden = "1";
			} else {
				bottom.dataset.showHidden = "";
			}
			const data = new FormData();
			data.append("update_entry_page_show_hidden_property", "1");
			data.append("show_hidden", bottom.dataset.showHidden);
			postForge("/api/update-user-setting", data, function(_, err) {
				if (err) {
					printErrorStatus(err);
					return;
				}
			});
			return;
		}
		let expander = event.target.closest(".thumbnailViewExpander");
		if (expander) {
			const thisEnt = expander.closest(".subEntry");
			const entPath = thisEnt.dataset.entryPath;
			const expand = !thisEnt.classList.contains("expanded");
			let selEnts = selectedEntries();
			if (selEnts.length != 0) {
				if (!selEnts.includes(thisEnt)) {
					thisEnt.classList.add("selected");
					selEnts.push(thisEnt);
					printSelectionStatus();
				}
			} else {
				selEnts = [thisEnt];
			}
			for (const ent of selEnts) {
				if (expand) {
					ent.classList.add("expanded");
				} else {
					ent.classList.remove("expanded");
				}
			}
			return;
		}
		expander = event.target.classList.contains("subEntryListExpander");
		if (expander) {
			const cont = event.target.closest(".subEntryListContainer");
			let conts = [cont]
			if (event.shiftKey) {
				const area = event.target.closest(".subEntryArea");
				conts = area.querySelectorAll(".subEntryListContainer");
			}
			const hide = cont.dataset.hide;
			for (const c of conts) {
				if (!hide) {
					c.dataset.hide = "1"
				} else {
					c.dataset.hide = ""
				}
			}
		}
		let hide = false;
		const handle = event.target.closest(".statusSelector, #updatePropertyPopup");
		if (handle != null) {
			hide = true;
			const mainDiv = document.querySelector(".main");
			const fn = function() {
				if (handle.classList.contains("statusSelector")) {
					const sel = handle;
					const thisEnt = sel.closest(".entry");
					const entPath = thisEnt.dataset.entryPath;
					if (thisEnt.classList.contains("subEntry")) {
						const editMode = subEntArea.classList.contains("editMode");
						if (!editMode) {
							return;
						}
						const selectedEnts = selectedEntries();
						if (selectedEnts.length != 0) {
							if (!selectedEnts.includes(thisEnt)) {
								thisEnt.classList.add("selected");
								selectedEnts.push(thisEnt);
								printSelectionStatus();
							}
						}
					}
					const err = toggleUpdatePropertyPopup(sel);
					if (err) {
						printErrorStatus(err);
						return;
					}
				} else {
					// an element inside of #updatePropertyPopup clicked
					const popup = handle;
					const thisEnt = document.querySelector(`.entry[data-entry-path="${popup.dataset.entryPath}"]`);
					const entPath = popup.dataset.entryPath;
					const item = event.target.closest(".selectStatusMenuItem");
					if (item != null) {
						// change status when user clicked .selectStatusMenuItem
						let selectedEnts = selectedEntries();
						if (selectedEnts.length != 0) {
							if (!selectedEnts.includes(thisEnt)) {
								thisEnt.classList.add("selected");
								selectedEnts.push(thisEnt);
								printSelectionStatus();
							}
						} else {
							selectedEnts = [thisEnt];
						}
						const sub = popup.dataset.sub;
						const data = new FormData();
						for (const ent of selectedEnts) {
							const dot = ent.querySelector(`.statusSelector[data-sub="${sub}"]`);
							if (!dot) {
								continue;
							}
							let path = ent.dataset.entryPath;
							if (sub != "") {
								path += "/" + sub;
							}
							data.append("path", path);
						}
						data.append("name", "status");
						data.append("value", item.dataset.value);
						postForge("/api/update-property", data, function(_, err) {
							if (err) {
								printErrorStatus(err);
								return;
							}
							for (const ent of selectedEnts) {
								const dot = ent.querySelector(`.statusSelector[data-sub="${sub}"]`);
								if (!dot) {
									continue;
								}
								dot.dataset.value = item.dataset.value;
							}
							const popup = document.querySelector("#updatePropertyPopup");
							popup.classList.remove("expose");
						});
					}
					const updateButton = event.target.closest(".propertyPickerUpdateButton");
					if (updateButton != null) {
						updateFromPropertyPicker();
					}
					const history = event.target.closest(".propertyPickerHistory");
					if (history != null) {
						let path = popup.dataset.entryPath;
						if (popup.dataset.sub) {
							path += "/" + popup.dataset.sub;
						}
						const prop = history.closest(".propertyPicker").querySelector(".propertyPickerName").dataset.value;
						window.location.href = "/logs?path=" + path + "&category=property&name=" + prop;
					}
				}
			}
			fn()
		} else if (startedInPropertyPopup) {
			hide = true;
		} else {
			if (closePropertyPopup()) {
				hide = true;
			}
		}
		if (event.target.closest(".assigneeInput") == null) {
			if (closeUserAutoCompleteMenu()) {
				hide = true;
			}
		}
		const reviewerLabel = event.target.closest(".reviewerLabel");
		if (reviewerLabel != null && !(event.altKey || event.metaKey) && !inEditMode) {
			goSearch("type: reviewer=" + reviewerLabel.dataset.reviewer);
			hide = true;
		}
		const dueLabel = event.target.closest(".dueLabel");
		if (dueLabel != null && !(event.altKey || event.metaKey) && !inEditMode) {
			const due = dueLabel.dataset.due;
			let ent = dueLabel.closest(".subEntry");
			const gs = dueLabel.closest(".grandSub");
			if (gs) {
				ent = gs.querySelector(".grandSubEntry");
			}
			const entType = ent.dataset.entryType;
			goSearch("type=" + entType + " due=" + due);
			hide = true;
		}
		if (event.target.closest(".infoContextMenuLoader") == null) {
			if (closeInfoContextMenu()) {
				hide = true;
			}
		}
		if (hide) {
			return;
		}
		if (!event.target.closest(".infoTitle, #footer") || event.target.closest("#footer .closeButton")) {
			const active = document.querySelector(".infoTitle.active");
			if (active) {
				active.classList.remove("active");
			}
		}
		if (event.target.closest(".grandSubAdderLoader")) {
			const grandSubAdding = document.querySelector(".grandSubArea.adding");
			if (grandSubAdding != null) {
				grandSubAdding.classList.remove("adding");
			}
			const subEnt = event.target.closest(".subEntry");
			if (selectedEntries().length != 0 && !subEnt.classList.contains("selected")) {
				subEnt.classList.add("selected");
				printSelectionStatus();
			}
			const area = event.target.closest(".grandSubArea");
			area.classList.add("adding");
			const input = area.querySelector(".grandSubAdderInput");
			// move cursor to end of input content
			const sel = window.getSelection();
		    sel.selectAllChildren(input);
		    sel.collapseToEnd();
		} else if (event.target.closest(".grandSubAdder") == null) {
			if (cancelGrandSubAdding()) {
				hide = true;
			}
		}
		if (hide) {
			return;
		}
		if (event.target.closest("#searchInput, #downloadAsExcelButton, .subEntry, #footer") == null) {
			if (stepOutEditMode(false)) {
				return;
			}
		}
		const scrollToTop = event.target.closest("#scrollToTop")
		if (scrollToTop) {
			window.scrollTo(window.scrollX, 0);
			scrollToTop.classList.remove("reveal");
		}
	}
	document.onkeydown = function(event) {
		if (event.repeat) {
			return;
		}
		if (document.querySelector("dialog[open]")) {
			return;
		}
		const ctrlPressed = event.ctrlKey || event.metaKey;
		if (event.code == "Escape") {
			// Will close floating UIs first, if any exists.
			let hide = false;
			if (closePropertyPopup()) {
				hide = true;
			}
			if (closeUserAutoCompleteMenu()) {
				hide = true;
			}
			if (closeInfoContextMenu()) {
				hide = true;
			}
			if (cancelGrandSubAdding()) {
				hide = true;
			}
			if (hide) {
				return;
			}
			stepOutEditMode(true);
			return;
		}
		if (event.target.closest(".propertyPickerValue")) {
			if ((ctrlPressed && event.code == "Enter") || event.code == "NumpadEnter") {
				if (event.isComposing) {
					// there are multiple signals coming in korean input mode
					return;
				}
				updateFromPropertyPicker();
				return;
			}
		}
		if (subEntArea.classList.contains("editMode")) {
			// key binding for edit mode
			// even in edit mode, text editing in user-editables shouldn't be interupted.
			const userEditables = ["TEXTAREA", "INPUT"];
			if (userEditables.includes(event.target.tagName)) {
				return;
			}
			if (event.target.contentEditable == "true") {
				return;
			}
			if (ctrlPressed && event.code == "KeyA") {
				event.preventDefault();
				let selEnt = document.querySelector(".subEntry.selected");
				if (!selEnt) {
					const entTypes = document.querySelectorAll(".subEntryListForType");
					if (entTypes.length > 1) {
						printErrorStatus("please select at least one entry to determine entry type");
						return;
					}
					const first = document.querySelector(".subEntry:not(.hidden)");
					if (!first) {
						return;
					}
					selEnt = first;
				}
				const typeList = selEnt.closest(".subEntryListForType");
				for (const group of typeList.querySelectorAll(".subEntryListContainer")) {
					if (group.dataset.hide) {
						continue;
					}
					const ents = group.querySelectorAll(".subEntry:not(.hidden)");
					for (const ent of ents) {
						ent.classList.add("selected");
					}
				}
				removeClass(subEntArea, "lastClicked");
				removeClass(subEntArea, "temporary");
				printSelectionStatus();
				return;
			}
			if (ctrlPressed && event.code == "KeyI") {
				event.preventDefault();
				let selEnt = document.querySelector(".subEntry.selected");
				if (!selEnt) {
					const first = document.querySelector(".subEntry:not(.hidden)");
					if (!first) {
						return;
					}
					selEnt = first;
				}
				const typ = selEnt.dataset.entryType;
				const typeEnts = document.querySelectorAll(`.subEntry:not(.hidden)[data-entry-type="${typ}"]`);
				for (const ent of typeEnts) {
					if (ent.classList.contains("selected")) {
						ent.classList.remove("selected");
					} else {
						ent.classList.add("selected");
					}
				}
				removeClass(subEntArea, "lastClicked");
				removeClass(subEntArea, "temporary");
				const firstSel = document.querySelector(".subEntry.selected");
				if (firstSel) {
					firstSel.classList.add("lastClicked");
				}
				printSelectionStatus();
				return;
			}
			if (ctrlPressed && event.code == "KeyF") {
				event.preventDefault();
				let query = "-mode:entry";
				const selEnts = selectedEntries();
				for (const ent of selEnts) {
					query += " " + ent.dataset.entryPath;
				}
				goSearch(query);
				return;
			}
		}
		if (ctrlPressed && event.code == "KeyC") {
			if (["INPUT", "TEXTAREA"].includes(event.target.nodeName)) {
				return;
			}
			if (getSelection().type == "Range") {
				// user has selected some text. don't copy anything else.
				return;
			}
			// need at least one entry selected or hovered
			let copyable = null;
			const copyables = document.querySelectorAll(".copyable:hover");
			if (copyables.length != 0) {
				copyable = copyables[copyables.length-1];
			}
			if (!copyable) {
				const selected = document.querySelector(".subEntry.selected");
				if (!selected) {
					return;
				}
				copyable = selected;
			}

			event.preventDefault();

			if (copyable.classList.contains("propertyPickerName")) {
				copyFromPropertyPicker(copyable);
				return;
			}
			const info = copyable.closest(".info");
			if (info) {
				copyFromInfo(info, copyable);
				return;
			}

			const subEnt = copyable.closest(".subEntry");
			if (!subEnt || !copyable.dataset.copyKey) {
				const copyKey = copyable.dataset.copyKey || "data";
				writeCopiedText(copyable.dataset.entryPath, copyKey, null, copyable);
				return;
			}

			let selEnts = selectedEntries();
			if (selEnts.length == 0) {
				selEnts = document.querySelectorAll(".subEntry:hover");
			}
			// multiple entries selected
			const copyKey = copyable.dataset.copyKey;
			const vals = [];
			for (const ent of selEnts) {
				let c = null;
				if (ent.dataset.copyKey == copyKey) {
					// querySelector does not work for self.
					c = ent;
				} else {
					c = ent.querySelector(`.copyable[data-copy-key="${copyKey}"]`);
				}
				if (!c) {
					continue;
				}
				vals.push(c.dataset.entryPath);
			}
			let num = String(selEnts.length);
			if (vals.length != selEnts.length) {
				num = String(vals.length) + " of " + String(selEnts.length);
			}
			writeCopiedText(vals.join("\n"), copyKey, num, copyable);
			return;
		}
		if (ctrlPressed && event.code == "KeyD") {
			event.preventDefault();
			const selEnts = selectedEntries();
			if (selEnts.length == 0) {
				 printErrorStatus("no entry selected");
				 return;
			}
			const thisEnt = selEnts[0];
			const entPath = thisEnt.dataset.entryPath;
			const expand = !thisEnt.classList.contains("expanded");
			for (const ent of selEnts) {
				if (expand) {
					ent.classList.add("expanded");
				} else {
					ent.classList.remove("expanded");
				}
			}
			return;
		}
	}
	document.onchange = function(event) {
		if (event.target.closest(".propertyPickerName")) {
			const popup = event.target.closest("#updatePropertyPopup");
			const nameInput = popup.querySelector(".propertyPickerName");
			if (nameInput.dataset.building) {
				// nameInput is on building. not an user event.
				return;
			}
			const entType = popup.dataset.entryType;
			if (entType == "") {
				printErrorStatus("entry type should not be empty.");
				return;
			}
			const prop = nameInput.value.trim();
			nameInput.dataset.value = prop;
			// change local cache
			LastPickedProperty[entType] = prop;
			// let server to remember
			const data = new FormData();
			data.append("update_picked_property", "1");
			data.append("entry_type", entType);
			data.append("picked_property", prop);
			postForge("/api/update-user-setting", data, function(_, err) {
				if (err) {
					printErrorStatus(err);
					return;
				}
				reloadPropertyPicker(popup, "property", prop, false);
				printStatus("done");
			});
			return;
		}
		const opt = event.target.closest(".subEntryListOption.groupByOption");
		if (opt) {
			const data = new FormData();
			data.append("update_entry_group_by", "1");
			data.append("group_by", opt.value);
			postForge("/api/update-user-setting", data, function(_, err) {
				if (err) {
					printErrorStatus(err);
					return;
				}
				location.reload();
			});
			return;
		}
	}
	document.oninput = function(event) {
		if (event.target.closest(".propertyPickerValue")) {
			const popup = event.target.closest("#updatePropertyPopup");
			const nameInput = popup.querySelector(".propertyPickerName");
			nameInput.dataset.error = "";
			nameInput.dataset.modified = "1";
			const updateButton = popup.querySelector(".propertyPickerUpdateButton");
			updateButton.classList.add("expose");
		}
	}
	const searchTypeSelect = document.querySelector("#searchTypeSelect");
	searchTypeSelect.onchange = function() {
		searchTypeSelect.classList.remove("notEffected");
	}
	const searchForm = document.querySelector("#searchForm");
	searchForm.onsubmit = function(event) {
		// it will be handled by searchInput.onkeydown;
		event.preventDefault();
		return false;
	}
	const searchInput = document.querySelector("#searchInput");
	searchInput.onkeydown = function(event) {
		if (event.code != "Enter" && event.code != "NumpadEnter") {
			return;
		}
		event.preventDefault();
		const formData = new FormData(searchForm);
		let query = formData.get("search");
		if (event.ctrlKey || event.metaKey) {
			// search by entry path mode
			const toks = [];
			for (let tok of query.split(" ")) {
				tok = tok.trim();
				if (tok == "/") {
					// don't contain root entry
					continue;
				}
				if (tok.startsWith("/")) {
					toks.push(tok);
				}
			}
			let newQuery = "-mode:entry";
			if (toks.length != 0) {
				newQuery += " " + toks.join(" ")
			}
			query = newQuery;
		}
		goSearch(query);
		return;
	}
	const searchButton = document.querySelector("#searchButton");
	searchButton.onclick = function(event) {
		const formData = new FormData(searchForm);
		const query = formData.get("search");
		goSearch(query);
		return;
	}
	const addQuickSearchForm = document.querySelector("#addQuickSearchForm");
	addQuickSearchForm.onsubmit = function(event) {
		const searchFormData = new FormData(searchForm);
		const searchFormParam = new URLSearchParams(searchFormData);
		const query = searchFormParam.get("search");
		let typeInQuery = false;
		for (let tok of query.split(" ")) {
			tok = tok.trim();
			if (tok.startsWith("type=")) {
				typeInQuery = true;
			}
		}
		if (typeInQuery || !searchFormParam.get("search_entry_type")) {
			searchFormParam.delete("search_entry_type");
		}
		const data = new FormData(addQuickSearchForm);
		data.set("update_quick_search", "1");
		data.set("quick_search_value", searchFormParam.toString());
		postForge("/api/update-user-setting", data, function(_, err) {
			if (err) {
				printErrorStatus(err);
				return;
			}
			location.reload();
		});
		return false;
	}
	const allInputs = document.getElementsByTagName("input");
	for (const input of allInputs) {
		input.autocomplete = "off";
	}
	const addExcelFile = document.getElementById("addExcelFile");
	if (addExcelFile != null) {
		addExcelFile.onchange = function() {
			const addExcelForm = document.getElementById("addExcelForm");
			submitForm(addExcelForm);
		}
	}
	const updateExcelFile = document.getElementById("updateExcelFile");
	if (updateExcelFile != null) {
		updateExcelFile.onchange = function() {
			const updateExcelForm = document.getElementById("updateExcelForm");
			submitForm(updateExcelForm);
		}
	}
	const excelDateString = function(d) {
		function pad(n) {
			if (n < 10) {
				return "0" + n.toString();
			}
			return n.toString();
		}
		const ymd = [d.getFullYear(), pad(d.getMonth()+1), pad(d.getDate())].join("-");
		const hms = [pad(d.getHours()), pad(d.getMinutes()), pad(d.getSeconds())].join("-");
		const date = ymd + "T" + hms;
		return date;
	}
	const handleDownloadExcel = function(req, name) {
		if (req.status != 200) {
			const r = new FileReader();
			r.onload = function() {
				printErrorStatus(r.result);
			}
			r.readAsText(req.response);
			return;
		}
		const disposition = req.getResponseHeader('Content-Disposition');
		if (!disposition) {
			printErrorStatus("reponse does not contain excel file");
			return;
		}
		if (disposition.indexOf("attachment") == -1) {
			printErrorStatus("reponse does not contain excel file");
			return;
		}
		const downloadURL = window.URL.createObjectURL(req.response);
		const a = document.createElement("a");
		a.href = downloadURL;
		a.download = name;
		a.click();
		setTimeout(function() {
			URL.revokeObjectURL(downloadURL);
		}, 100)
	}
	const downloadAsExcelButton = document.getElementById("downloadAsExcelButton");
	if (downloadAsExcelButton != null) {
		downloadAsExcelButton.onclick = function() {
			let editMode = false;
			const subEntArea = document.querySelector(".subEntryArea");
			if (subEntArea.classList.contains("editMode")) {
				editMode = true;
			}
			const ents = document.querySelectorAll(".subEntry");
			if (ents.length == 0) {
				printErrorStatus("no sub-entry exists");
				return;
			}
			const paths = [];
			for (const ent of ents) {
				if (window.getComputedStyle(ent).display == "none") {
					// invisible entry shouldn't be exported.
					continue
				}
				if (editMode && !ent.classList.contains("selected")) {
					continue;
				}
				paths.push(ent.dataset.entryPath);
			}
			if (paths.length == 0) {
				printErrorStatus("no sub-entry selected");
				return;
			}
			const formData = new FormData();
			for (const path of paths) {
				formData.append("paths", path);
			}
			const req = new XMLHttpRequest();
			req.responseType = "blob";
			req.open("post", "/download-as-excel");
			req.send(formData);
			req.onload = function() {
				let suffix = ""
				if (editMode) {
					suffix = "-selected";
				}
				const d = new Date();
				const name = "forge-" + excelDateString(d) + suffix + ".xlsx";
				handleDownloadExcel(req, name);
			}
			req.onerror = function(err) {
				printErrorStatus("network error occurred. please check whether the server is down.");
			}
		}
	}
	const backupAsExcelButton = document.getElementById("backupAsExcelButton");
	if (backupAsExcelButton != null) {
		backupAsExcelButton.onclick = function() {
			const dirEntry = document.querySelector(".dirEntry");
			if (!dirEntry) {
				console.log("no directory entry exists to archive")
				return;
			}
			const formData = new FormData();
			formData.append("root", dirEntry.dataset.entryPath);
			const req = new XMLHttpRequest();
			req.responseType = "blob";
			req.open("post", "/backup-as-excel");
			req.send(formData);
			req.onload = function() {
				const d = new Date();
				const name = "forge-" + excelDateString(d) + "-backup" + ".xlsx";
				handleDownloadExcel(req, name);
			}
			req.onerror = function(err) {
				printErrorStatus("network error occurred. please check whether the server is down.");
			}
		}
	}
	const pinnedPaths = document.getElementsByClassName("pinnedPathLink");
	for (const pp of pinnedPaths) {
		pp.onclick = function(event) {
			window.location.href = pp.dataset.path;
		}
		bindReorderDrag(
			pp,
			"pinnedPathLink",
			"pinnedPathDropZone",
			"pinnedPathDeleteButton",
			function(event, item, paths) {
				for (const p of paths) {
					if (p == item) {
						continue;
					}
					const rect = p.getBoundingClientRect();
					if (event.clientY < rect.top + rect.height/2) {
						p.parentNode.insertBefore(item, p);
						break;
					}
					if (p.nextElementSibling == null) {
						p.parentNode.appendChild(item);
						break;
					}
				}
			},
			function(at) {
				updatePinnedPath(pp.dataset.path, at);
			},
		);
	}
	const quickSearches = document.getElementsByClassName("quickSearchLink");
	for (const qs of quickSearches) {
		qs.onclick = function(event) {
			// for historical reason, the data encoded as uri string
			const p = new URLSearchParams(qs.dataset.search);
			let query = "";
			if (p.get("search_entry_type")) {
				query += "type=" + p.get("search_entry_type");
			}
			if (p.get("search_query")) {
				if (query) {
					query += " ";
				}
				query += p.get("search_query");
			}
			if (p.get("search")) {
				if (query) {
					query += " ";
				}
				query += p.get("search");
			}
			goSearch(query);
			return;
		}
		bindReorderDrag(
			qs,
			"quickSearchLink",
			"quickSearchDropZone",
			"quickSearchDeleteButton",
			function(event, item, searches) {
				for (const s of searches) {
					if (s == item) {
						continue;
					}
					const rect = s.getBoundingClientRect();
					if (event.clientY < rect.top || rect.top + rect.height <= event.clientY) {
						continue;
					}
					if (event.clientX < rect.left + rect.width) {
						if (event.clientX < rect.left + rect.width/2) {
							s.parentNode.insertBefore(item, s);
							break;
						}
						const next = s.nextElementSibling;
						if (next == null) {
							s.parentNode.appendChild(item);
							break;
						}
						s.parentNode.insertBefore(item, next);
						break;
					}
				}
			},
			function(at) {
				updateQuickSearch(qs.dataset.key, at, false);
			},
		);
	}
	const subEntArea = document.querySelector(".subEntryArea");
	for (const dot of document.getElementsByClassName("summaryDot")) {
		dot.onclick = function(event) {
			// go to the entry the dot is indicating.
			// *unless* user want to edit the entry in the current page.
			if (event.altKey || event.ctrlKey || event.metaKey) {
				return;
			}
			if (subEntArea.classList.contains("editMode")) {
				return;
			}
			window.location.href = dot.dataset.entryPath;
			return;
		}
	}
	let alreadyHandled = false;
	let mousedownId = 0;
	const subEntries = document.getElementsByClassName("subEntry");
	for (const ent of subEntries) {
		ent.onmousedown = function(event) {
			if (event.button != 0) {
				// not a left mouse button
				return;
			}
			for (const cls of ["searchLink", "tagLink", "entryLink"]) {
				if (event.target.classList.contains(cls)) {
					event.stopPropagation();
					event.preventDefault();
					// it's moving to another page
					return;
				}
			}
			alreadyHandled = false;
			if (subEntArea.classList.contains("editMode")) {
				// prevent text selection
				// TODO: mouse dragging should be prevented as well
				if (event.shiftKey) {
					event.preventDefault();
					return;
				}
				return;
			}
			// Treat alt+click as a command to turn on editMode immediately.
			// NOTE: ctrlKey and metaKey are also binded to see which is better key binding.
			// I might eventually remove altKey binding.
			if (event.altKey || event.ctrlKey || event.metaKey) {
				subEntArea.classList.add("editMode");
				printStatus("edit mode");
				alreadyHandled = true;
				return;
			}
			// Two conditions should met to turn on editMode.
			// User holding mouse down for reasonable duration,
			// and mouse movement should be relatively small. (to distinguish it from text selection)
			function matchMousedownId(n) {
				// Do not merge this function into setTimeout function,
				// It will not working correctly because of mousedownId variable scope.
				return mousedownId == n
			}
			function distance(dx, dy) {
				return Math.sqrt(Math.pow(dx, 2) + Math.pow(dy, 2))
			}
			// ids aren't usually typed as float, but it's ok here.
			mousedownId = Math.random();
			const id = mousedownId;
			const x1 = event.clientX;
			const y1 = event.clientY;
			let x2 = x1;
			let y2 = y1;
			ent.onmousemove = function(ev) {
				x2 = ev.clientX;
				y2 = ev.clientY;
			}
			setTimeout(function() {
				ent.onmousemove = function() {}
				if (!matchMousedownId(id)) {
					return;
				};
				alreadyHandled = true;
				if (distance(x2-x1, y2-y1) > 5) {
					return;
				}
				subEntArea.classList.add("editMode");
				printStatus("edit mode");
			}, 500)
		}
		ent.onmouseup = function(event) {
			// Mouse would be up-ed inside of ".statusDot, .infoTitle, .assigneeInput". It is ok.
			mousedownId = 0;
		}
		ent.onclick = function(event) {
			if (event.target.closest("a")) {
				// it will go to other page. keep this state.
				return;
			}
			if (
				document.querySelector("#updatePropertyPopup.expose") ||
				document.querySelector(".grandSubArea.adding")
			) {
				// close those first.
				// a bit clunky where most logic is on document.onclick,
				// but entry selection is separate from that.
				return;
			}
			if (event.target.closest(".statusDot, .summaryDot, .infoTitle, .assigneeInput, .pathText, .thumbnailViewExpander") != null) {
				return;
			}
			if (!alreadyHandled && subEntArea.classList.contains("editMode")) {
				// check new entry is same type with current selected entry, otherwise it cannot be expanded.
				const selEnt = document.querySelector(".subEntry.selected");
				if ((selEnt != null) && (ent.dataset.entryType != selEnt.dataset.entryType)) {
					printErrorStatus("entry type is different from selected entries");
					return;
				}
				if (!event.shiftKey || subEntArea.querySelector(".lastClicked") == null) {
					// select/deselect single entry.
					if (ent.classList.contains("selected")) {
						ent.classList.remove("selected");
					} else {
						ent.classList.add("selected");
					}
					for (const temp of subEntArea.querySelectorAll(".temporary")) {
						temp.classList.remove("temporary");
					}
					removeClass(subEntArea, "lastClicked");
					ent.classList.add("lastClicked");
				} else {
					// select/deselect multiple entries.
					const lastClicked = subEntArea.querySelector(".lastClicked");
					for (const temp of subEntArea.querySelectorAll(".temporary")) {
						temp.classList.remove("temporary");
						if (temp == lastClicked) {
							continue;
						}
						// revert to the previous status
						if (temp.classList.contains("selected")) {
							temp.classList.remove("selected");
						} else {
							temp.classList.add("selected");
						}
					}
					const range = [];
					const subEnts = document.getElementsByClassName("subEntry");
					for (let i = 0; i < subEnts.length; i++) {
						const e = subEnts[i];
						if (e == ent || e == lastClicked) {
							range.push(i);
						}
					}
					if (range.length == 1) {
						range.push(range[0]);
					}
					if (range.length != 2) {
						printErrorStatus("could not find selection range");
						return;
					}
					const [from, to] = range;
					for (let i = from; i <= to; i++) {
						const e = subEnts[i];
						if (e.classList.contains("hidden")) {
							continue;
						}
						e.classList.add("temporary");
						if (lastClicked.classList.contains("selected")) {
							e.classList.add("selected");
						} else {
							e.classList.remove("selected");
						}
					}
				}
				printSelectionStatus();
			}
		}
	}
	const pickedPropertyInput = document.querySelector(".propertyPickerValue");
	pickedPropertyInput.onmousedown = function(event) {
		const rect = pickedPropertyInput.getBoundingClientRect();
		pickedPropertyInput.dataset.width = rect.width + "px";
		pickedPropertyInput.dataset.height = rect.height + "px";
	}
	pickedPropertyInput.onmouseup = function(event) {
		const rect = pickedPropertyInput.getBoundingClientRect();
		const width = rect.width + "px";
		const height = rect.height + "px";
		if (pickedPropertyInput.dataset.width == width && pickedPropertyInput.dataset.height == height) {
			return;
		}
		pickedPropertyInput.dataset.oldWidth = width;
		pickedPropertyInput.dataset.oldHeight = height;
		const w = width.slice(0, -2);
		const h = height.slice(0, -2);
		const size = w + "x" + h;
		const data = new FormData();
		data.append("update_picked_property_input_size", size);
		data.append("size", size);
		postForge("/api/update-user-setting", data, function(_, err) {
			if (err) {
				printErrorStatus(err);
				return;
			}
		});
	}
	const statusLabelers = document.getElementsByClassName("statusLabeler");
	for (const labeler of statusLabelers) {
		const label = document.getElementById("statusLabel");
		labeler.onmouseenter = function(event) {
			labeler.appendChild(label);
			label.innerText = labeler.dataset.value || "(none)";
			label.classList.remove("nodisplay");
			const right = labeler.closest(".right");
			const offset = offsetFrom(labeler, right);
			label.style.left = String(offset.left - 4) + "px";
			label.style.top = String(offset.top - label.offsetHeight - 3) + "px";
		}
		labeler.onmouseleave = function(event) {
			label.classList.add("nodisplay");
		}
	}
	const thumbs = document.getElementsByClassName('thumbnail');
	for (const thumb of thumbs) {
		thumb.onmouseenter = function(event) {
			thumb.appendChild(document.getElementById("updateThumbnailButton"));
			thumb.appendChild(document.getElementById("deleteThumbnailButton"));
		}
		thumb.ondragover = function(event) {
			event.stopPropagation();
			event.preventDefault();
			thumb.classList.add("prepareDrop");
		}
		thumb.ondragleave = function(event) {
			event.stopPropagation();
			event.preventDefault();
			thumb.classList.remove("prepareDrop");
		}
		thumb.ondrop = function(event) {
			event.stopPropagation();
			event.preventDefault();
			const thumbInput = document.getElementById("updateThumbnailInput");
			thumbInput.files = event.dataTransfer.files;
			updateThumbnail(thumb);
			thumb.classList.remove("prepareDrop");
		}
	}
	const thumbInput = document.getElementById("updateThumbnailInput");
	thumbInput.onchange = function(event) {
		event.stopPropagation();
		event.preventDefault();
		const thumb = thumbInput.closest(".thumbnail");
		updateThumbnail(thumb);
	}
	const delThumbButton = document.getElementById("deleteThumbnailButton");
	delThumbButton.onclick = function(event) {
		event.stopPropagation();
		event.preventDefault();
		const thumb = delThumbButton.closest(".thumbnail");
		deleteThumbnail(thumb);
	}
	const assigneeInputs = document.getElementsByClassName("assigneeInput")
	for (const input of assigneeInputs) {
		let called = CalledByName[input.dataset.assignee];
		if (!called) {
			called = "";
		}
		input.innerText = called;
		input.value = called;
		input.dataset.oldValue = called;
		input.onfocus = function(event) {
			const editMode = subEntArea.classList.contains("editMode");
			if (!editMode) {
				input.blur();
			}
		}
		autoComplete(input, AllUserLabels, AllUserNames, function(value) {
			const thisEnt = input.closest(".subEntry");
			const entPath = thisEnt.dataset.entryPath;
			let selectedEnts = selectedEntries();
			if (selectedEnts.length != 0) {
				if (!selectedEnts.includes(thisEnt)) {
					thisEnt.classList.add("selected");
					selectedEnts.push(thisEnt);
					printSelectionStatus();
				}
			} else {
				if (value == input.dataset.oldValue) {
					return;
				}
				selectedEnts = [thisEnt];
			}
			const data = new FormData();
			const paths = []
			for (const ent of selectedEnts) {
				data.append("path", ent.dataset.entryPath);
			}
			data.append("name", "assignee");
			data.append("value", value);
			postForge("/api/update-property", data, function(_, err) {
				if (err) {
					printErrorStatus(err);
					return;
				}
				const called = CalledByName[value];
				for (const ent of selectedEnts) {
					const inp = ent.getElementsByClassName("assigneeInput")[0];
					inp.dataset.oldValue = called;
					inp.value = called;
					inp.innerText = called;
				}
				printStatus("done");
			});
		});
	}
	const grandSubAdderInputs = document.querySelectorAll(".grandSubAdderInput");
	for (const input of grandSubAdderInputs) {
		input.onkeydown = function(event) {
			if (event.key == "Enter") {
				event.preventDefault();
				const thisEnt = event.target.closest(".subEntry");
				const sub = input.textContent;
				if (sub.includes(" ")) {
					printErrorStatus("cannot create entry with name that has space: " + sub);
					return;
				}
				let selected = selectedEntries();
				if (selected.length == 0) {
					selected = [thisEnt];
				}
				const paths = [];
				const types = [];
				for (const sel of selected) {
					if (sel.querySelector(`.grandSubEntry[data-sub="${sub}"]`)) {
						// The parent already has entry we want to create.
						continue;
					}
					let parent = sel.dataset.entryPath;
					if (parent == "/") {
						parent = "";
					}
					paths.push(parent + "/" + sub);
					// BUG: 'fx/a' entry should follow possibleSubTypes of 'fx', not selected entry
					// find real types for grand sub entries
					types.push(sel.dataset.possibleSubTypes);
				}
				if (paths.length == 0) {
					printStatus("nothing to do; all the entries already have '" + sub + "' entry");
					return;
				}
				const data = new FormData();
				for (const i in paths) {
					data.append("path", paths[i]);
					data.append("type", types[i]);
				}
				postForge("/api/add-entry", data, function(_, err) {
					if (err) {
						printErrorStatus("cannot add entry: " + err);
						return;
					}
					const d = new FormData();
					for (const path of paths) {
						const toks = path.split("/");
						const sub = toks.pop();
						const parent = toks.join("/");
						d.append("path", path);
					}
					postForge("/api/get-entries", d, function(ents, err) {
						if (err) {
							printErrorStatus("cannot get entry: " + err);
							return;
						}
						for (const ent of ents) {
							const path = ent.Path;
							if (!path.endsWith(sub)) {
								console.log("wanted to create sub entry" + sub + " but actaully created:" + path);
								return;
							}
							let parent = path.slice(0, path.length - sub.length - 1);
							if (parent == "") {
								parent = "/";
							}
							const prop = ent.Property;
							const tmpl = document.createElement("template");
							tmpl.innerHTML = `<div class="summaryDot statusLabeler statusSelector grandSubEntry"></div>`;
							const gsub = tmpl.content.firstChild;
							gsub.innerText = sub;
							gsub.dataset.sub = sub;
							gsub.dataset.entryType = ent.Type;
							gsub.dataset.value = "";
							if (prop.status) {
								gsub.dataset.value = prop.status.Value;
							}
							// temporary border for letting user notice new gsub entries. (until reload page)
							gsub.style.border = "1px solid #f84";
							const subEnt = document.querySelector(`.subEntry[data-entry-path="${parent}"]`);
							if (!subEnt) {
								// this could happen when user created non-direct child. eg. fx/main
								// TODO: handle this gracefully
								continue;
							}
							const gsubEnts = subEnt.querySelector(`.grandSubEntries`);
							gsubEnts.append(gsub);
							// TODO: hover on the new gsub entries doesn't work
						}
						const gsubArea = thisEnt.querySelector(".grandSubArea");
						gsubArea.classList.remove("adding");
						const adderInput = thisEnt.querySelector(".grandSubAdderInput");
						adderInput.innerHTML = "";
						printStatus("done");
					});

				});
			}
		}
	}
	const infoSelectors = document.getElementsByClassName("infoSelector");
	for (const s of infoSelectors) {
		const tgl = s.closest(".infoCategoryToggle");
		s.onclick = function() {
			showCategoryInfos(tgl.dataset.category);
		}
	}
	const infoContextMenuLoaders = document.getElementsByClassName("infoContextMenuLoader");
	for (const loader of infoContextMenuLoaders) {
		loader.onclick = function(event) {
			event.stopPropagation();
			event.preventDefault();
			const ent = loader.closest(".entry");
			const info = loader.closest(".info");
			if (info == null) {
				console.log("info not found");
				return;
			}
			const infoHistoryPage = "/logs?path=" + info.dataset.entryPath + "&category=" + info.dataset.category + "&name=" + info.dataset.name;
			if (info.dataset.category == "property") {
				location.href = infoHistoryPage;
				return;
			}
			const menu = document.getElementById("infoContextMenu");
			if (currentContextMenuLoader == loader) {
				currentContextMenuLoader = null;
				menu.classList.add("invisible");
				return;
			}
			const infoHistory = menu.getElementsByClassName("infoHistory")[0];
			infoHistory.href = infoHistoryPage;
			const infoDelete = menu.getElementsByClassName("infoDelete")[0];
			infoDelete.classList.remove("nodisplay");
			if (info.dataset.category == "property") {
				infoDelete.classList.add("nodisplay");
			}
			if (info.dataset.category == "environ" && info.dataset.entryPath != ent.dataset.entryPath) {
				infoDelete.classList.add("nodisplay");
			}
			infoDelete.onclick = function(ev) {
				ev.preventDefault();
				const dlg = document.querySelector("#deleteInfoDialog");
				const ctg = info.dataset.category;
				dlg.querySelector(".title").innerText = "Delete " + ctg.charAt(0).toUpperCase() + ctg.substring(1);
				dlg.querySelector(".content").innerText = "Do you really want to delete '" + info.dataset.name + "' " + info.dataset.category + "?"
				dlg.showModal();
				const cancelBtn = dlg.querySelector(".cancelButton");
				cancelBtn.onclick = function() {
					dlg.close();
				}
				const confirmBtn = dlg.querySelector(".confirmButton");
				confirmBtn.onclick = function() {
					const api = "/api/delete-" + info.dataset.category;
					const data = new FormData();
					data.append("path", info.dataset.entryPath);
					data.append("name", info.dataset.name);
					postForge(api, data, function(_, err) {
						if (err) {
							printErrorStatus(err);
							dlg.close();
							return;
						}
						location.reload();
					});
				}
			}
			const x = loader.offsetLeft;
			const y = loader.offsetTop + loader.offsetHeight;
			menu.classList.remove("invisible");
			menu.style.left = x + "px";
			menu.style.top = y + "px";
			currentContextMenuLoader = loader;
		}
	}
	const addSubEntForms = document.querySelectorAll(".addSubEntryForm");
	for (const form of addSubEntForms) {
		form.onsubmit = function() {
			const value = form.name.value.trim();
			if (value == "") {
				printErrorStatus("nothing to submit");
				return false;
			}
			let parent = form.dataset.parent;
			if (parent == "/") {
				// prevent double slash on paths.
				parent = "";
			}
			const type = form.dataset.type;
			const data = new FormData();
			for (const name of form.name.value.split(" ")) {
				const path = parent + "/" + name;
				data.append("path", path);
				data.append("type", type);
			}
			postForge("/api/add-entry", data, function(_, err) {
				if (err) {
					printErrorStatus(err);
					return;
				}
				location.reload(true);
			});
			// Handled already, no need to submit again.
			return false;
		}
	}
	const dueLabels = document.querySelectorAll(".dueLabel")
	for (const el of dueLabels) {
		const due = el.dataset.due;
		if (due) {
			const start = new Date();
			const end = new Date(due);
			const n = workdayLeft(start, end);
			if (n <= 3) {
				el.classList.add("dueComming");
			}
			el.innerText = ddayForm(n);
		}
	}
	const scrollToTop = document.querySelector("#scrollToTop");
	scrollToTop.onmouseenter = function() {
		scrollToTop.classList.add("reveal");
		scrollToTop.style.opacity = 1;
	}
	scrollToTop.onmouseleave = function() {
		scrollToTop.classList.remove("reveal");
		scrollToTop.style.opacity = scrollToTopOpacity();
	}
	window.onscroll = function(event) {
		if (scrollToTop.classList.contains("reveal")) {
			scrollToTop.style.opacity = 1;
		} else {
			scrollToTop.style.opacity = scrollToTopOpacity();
		}
	}
	scrollToTop.style.opacity = scrollToTopOpacity();
	loadLinkedEntryStatus(".assetLink", ".assetStatus");
	loadLinkedEntryStatus(".keyshotLink", ".keyshotStatus");
	const convToCalleds = document.querySelectorAll(".convToCalled");
	for (const conv of convToCalleds) {
		const called = CalledByName[conv.dataset.user]
		conv.innerText = called;
	}
	const subEntryInfoTops = document.querySelectorAll(".subEntryInfoTop");
	for (const top of subEntryInfoTops) {
		top.onmouseenter = function(event) {
			top.appendChild(document.getElementById("infoHistoryLink"));
		}
	}
}

function loadLinkedEntryStatus(linkSelector, dotSelector) {
	for (const link of document.querySelectorAll(linkSelector)) {
		getEntry(
			link.dataset.entryPath,
			function(ent) {
				const dot = link.querySelector(dotSelector);
				dot.dataset.entryType = ent.Type;
				const status = ent.Property["status"];
				if (status) {
					dot.dataset.value = status.Value;
				}
			},
			function(err) {
				link.classList.add("fail");
				link.title = err;
			},
		);
	}
}

const EntryCache = {};

// getEntry fetches an entry once per path and passes the cached result to callers.
function getEntry(path, onget, onfail) {
	if (!EntryCache[path]) {
		EntryCache[path] = new Promise(function(resolve, reject) {
			const data = new FormData();
			data.append("path", path);
			postForge("/api/get-entry", data, function(ent, err) {
				if (err) {
					reject(err);
					return;
				}
				resolve(ent);
			});
		});
	}
	EntryCache[path].then(onget, onfail);
}

function getProperties(paths, prop, onget) {
	if (paths.length == 0) {
		onget([]);
		return;
	}
	const data = new FormData();
	for (const path of paths) {
		data.append("path", path);
		data.append("name", prop);
	}
	data.append("generous", "1");
	postForge("/api/get-properties", data, function(props, err) {
		if (err) {
			printErrorStatus(err);
			return;
		}
		onget(props);
	});
}

// writeCopiedText writes text to the clipboard and shows status feedback.
// It briefly highlights highlightElem when provided.
function writeCopiedText(text, label, countInfo, highlightElem) {
	let show = text;
	if (show.length > 50) {
		show = show.slice(0, 50) + "...";
	}
	const onwrite = function() {
		if (countInfo) {
			printStatus(label + " copied from " + countInfo + " entries: " + show);
		} else {
			printStatus(label + " copied: " + show);
		}
		if (highlightElem) {
			highlightElem.classList.add("highlight");
			setTimeout(function() {
				highlightElem.classList.remove("highlight");
			}, 500);
		}
	};
	const onfail = function() {
		printErrorStatus("failed to copy data");
	};
	navigator.clipboard.writeText(text).then(onwrite, onfail);
}

// copyEntriesProperty fetches and copies evaluated property values for targetEnts.
function copyEntriesProperty(targetEnts, sub, prop, copyable) {
	const paths = [];
	for (const ent of targetEnts) {
		let path = ent.dataset.entryPath;
		if (sub != "") {
			if (ent.querySelector(`.grandSubEntry[data-sub="${sub}"]`) == null) {
				continue;
			}
			path += "/" + sub;
		}
		paths.push(path);
	}
	getProperties(paths, prop, function(props) {
		const text = props.map(function(p) { return p.Eval; }).join("\n");
		let label = prop;
		if (sub != "") {
			label = sub + " " + prop;
		}
		let countInfo = String(props.length);
		if (props.length != targetEnts.length) {
			countInfo += " of " + String(targetEnts.length);
		}
		if (targetEnts.length == 1 && targetEnts[0].classList.contains("dirEntry")) {
			countInfo = null;
		}
		writeCopiedText(text, label, countInfo, copyable);
	});
}

// copyFromPropertyPicker copies the selected property, environ, or access value in the popup.
function copyFromPropertyPicker(copyable) {
	const popup = copyable.closest("#updatePropertyPopup");
	const ctg = copyable.dataset.category;
	const prop = copyable.dataset.value;
	if (prop == "") {
		return;
	}
	if (prop.startsWith("*")) {
		// *environ and *access are bulk list editors, not single items.
		printStatus("not support copy: " + prop);
		return;
	}
	const entPath = popup.dataset.entryPath;
	if (ctg == "environ" || ctg == "access") {
		// Opened from a single environ or access item in .dirEntryInfo.
		const api = ctg == "environ" ? "/api/entry-environs" : "/api/entry-access-list";
		const data = new FormData();
		data.append("path", entPath);
		postForge(api, data, function(items, err) {
			if (err) {
				printErrorStatus(err);
				return;
			}
			for (const item of items) {
				if (item.Name == prop) {
					writeCopiedText(item.Eval, prop, null, copyable);
					return;
				}
			}
		});
		return;
	}
	const thisEnt = document.querySelector(`.entry[data-entry-path="${entPath}"]`);
	let targetEnts = [thisEnt];
	if (!thisEnt.classList.contains("dirEntry")) {
		const sel = selectedEntries();
		if (sel.length != 0) {
			if (!sel.includes(thisEnt)) {
				thisEnt.classList.add("selected");
				sel.push(thisEnt);
				printSelectionStatus();
			}
			targetEnts = sel;
		}
	}
	copyEntriesProperty(targetEnts, popup.dataset.sub, prop, copyable);
}

// copyFromInfo fetches and copies the evaluated value for an .info element.
function copyFromInfo(info, copyable) {
	const ctg = info.dataset.category;
	const prop = info.dataset.name;
	const subEnt = info.closest(".subEntry");
	if (!subEnt) {
		const data = new FormData();
		data.append("path", info.dataset.entryPath);
		data.append("name", prop);
		postForge("/api/get-" + ctg, data, function(res, err) {
			if (err) {
				printErrorStatus(err);
				return;
			}
			writeCopiedText(res.Eval, prop, null, copyable);
		});
		return;
	}
	let targetEnts = selectedEntries();
	if (targetEnts.length == 0) {
		targetEnts = [subEnt];
	}
	copyEntriesProperty(targetEnts, "", prop, copyable);
}

function scrollToTopOpacity() {
	let op = (window.scrollY - 300) / 1000;
	op = Math.max(Math.min(op, 1), 0);
	return op * 0.1;
}

window.onpageshow = function() {
	const thumbnailImgs = document.getElementsByClassName("thumbnailImg");
	for (const img of thumbnailImgs) {
		if ((window.getComputedStyle(img).visibility == "visible") && (img.naturalWidth == 0)) {
			// TODO: It seems the following argument isn't true anymore. Please check again if we can delete this code.
			//
			// This means we uploaded the thumbnail, but doesn't show properly
			// as we arrive this page with browser's previous button.
			// Interestingly the "?t=curent-time" part are gone (at least) in firefox.
			// It makes the browser uses the old 'not found' cache.
			img.src = img.src.split("?")[0] + "?t=" + new Date().getTime();
		}
	}
}

function submitForm(form) {
	printStatus("updating...")
	const req = new XMLHttpRequest();
	req.open(form.method, form.action);
	req.send(new FormData(form));
	req.onload = function() {
		if (req.status == 200) {
			location.reload();
		} else {
			try {
				const j = JSON.parse(req.responseText);
				printErrorStatus(j.Err);
			} catch {
				printErrorStatus(req.responseText);
			}
		}
	}
	req.onerror = function(err) {
		printErrorStatus("network error occurred. please check whether the server is down.");
	}
}

function goSearch(query) {
	const p = new URLSearchParams(window.location.search);
	if (query.startsWith("& ")) {
		// add to the current query
		let q = p.get("search");
		if (!q) {
			q = "";
		}
		const toks = query.split(" ").slice(1);
		for (let t of toks) {
			t = t.trim();
			if (!t) {
				continue;
			}
			if (q) {
				q += " ";
			}
			q += t;
		}
		query = q;
	} else {
		// user might have changed search_entry_type.
		// in '&' search case search type should not changed.
		const sel = document.querySelector("#searchTypeSelect");
		p.set("search_entry_type", sel.value)
	}
	p.set("search", query);
	const area = document.querySelector("#searchArea");
	location.href = area.dataset.searchFrom + "?" + p.toString();
}

function workdayLeft(start, end) {
	const startDay = new Date(start.toDateString());
	const endDay = new Date(end.toDateString());
	const day = 24 * 60 * 60 * 1000;
	const startWeek = startDay - (startDay.getDay()  * day);
	const endWeek = endDay - (endDay.getDay()  * day);
	let n = (endWeek - startWeek) / (7 * day) * 5;
	n -= Math.min(startDay.getDay(), 5);
	n += Math.min(endDay.getDay(), 5);
	return n
}

function ddayForm(n) {
	const t = String(Math.abs(n));
	let c = "+";
	if (n >= 0) {
		c = "-";
	}
	return "D" + c + t;
}

function removeClass(parent, clsName) {
	const elems = parent.getElementsByClassName(clsName);
	for (const e of elems) {
		e.classList.remove(clsName);
	}
}

function offsetFrom(elem, target) {
	if (!target) {
		return {top: 0, left: 0};
	}
	let top = elem.offsetTop;
	let left = elem.offsetLeft;
	let parent = elem.offsetParent;
	while (parent) {
		top += parent.offsetTop;
		left += parent.offsetLeft;
		if (parent == target) {
			break
		}
		parent = parent.offsetParent;
	}
	return {top: top, left: left};
}

function getOffset(el) {
  const rect = el.getBoundingClientRect();
  return {
    left: rect.left + window.scrollX,
    top: rect.top + window.scrollY
  };
}

function removeDragDropEvents(el) {
	el.ondragenter = null;
	el.ondragover = null;
	el.ondragleave = null;
	el.ondrop = null;
}

function bindReorderDrag(item, itemClass, zoneId, delBtnId, moveOnDragOver, onSave) {
	const findItemIndex = function(items) {
		for (let i = 0; i < items.length; i++) {
			if (items[i] == item) {
				return i;
			}
		}
		return -1;
	}
	item.ondragstart = function(event) {
		event.dataTransfer.effectAllowed = "move";
		const zone = document.getElementById(zoneId);
		zone.ondragover = function(event) {
			event.preventDefault();
			event.dataTransfer.dropEffect = "move";
			moveOnDragOver(event, item, document.getElementsByClassName(itemClass));
		}
		zone.ondragleave = function(event) {
			event.preventDefault();
			event.dataTransfer.dropEffect = "none";
		}
		zone.ondrop = function(event) {
			const at = findItemIndex(document.getElementsByClassName(itemClass));
			if (at == -1) {
				console.log("unable to find drop target from " + itemClass);
				return;
			}
			onSave(at);
		}
		const del = document.getElementById(delBtnId);
		del.classList.remove("nodisplay");
		del.ondragenter = function(ev) {
			ev.preventDefault();
			ev.dataTransfer.dropEffect = "move";
			del.classList.add("prepareDrop");
		}
		del.ondragover = function(ev) {
			ev.preventDefault();
			ev.dataTransfer.dropEffect = "move";
			del.classList.add("prepareDrop");
		}
		del.ondragleave = function(ev) {
			ev.preventDefault();
			ev.dataTransfer.dropEffect = "none";
			del.classList.remove("prepareDrop");
		}
		del.ondrop = function(ev) {
			ev.preventDefault();
			ev.stopPropagation();
			onSave(-1);
		}
	}
	item.ondragend = function(event) {
		const zone = document.getElementById(zoneId);
		removeDragDropEvents(zone);
		const del = document.getElementById(delBtnId);
		removeDragDropEvents(del);
		del.classList.add("nodisplay");
		if (event.dataTransfer.dropEffect != "none") {
			return;
		}
		const items = document.getElementsByClassName(itemClass);
		const curIdx = findItemIndex(items);
		if (curIdx == -1) {
			console.log("unable to find drop target from " + itemClass);
			return;
		}
		const origIdx = parseInt(item.dataset.idx);
		if (curIdx == origIdx) {
			return;
		}
		if (curIdx > origIdx) {
			item.parentNode.insertBefore(item, item.parentNode.children[origIdx]);
			return;
		}
		if (origIdx+1 == items.length) {
			item.parentNode.appendChild(item);
			return;
		}
		item.parentNode.insertBefore(item, item.parentNode.children[origIdx+1]);
	}
}

function updatePinnedPath(path, at) {
	const data = new FormData();
	data.append("update_pinned_path", "1");
	data.append("pinned_path", path);
	data.append("pinned_path_at", at);
	postForge("/api/update-user-setting", data, function(_, err) {
		if (err) {
			printErrorStatus(err);
			return;
		}
		location.reload();
	});
}

function updateQuickSearch(path, at, override) {
	const data = new FormData();
	data.append("update_quick_search", "1");
	data.append("quick_search_name", path);
	data.append("quick_search_at", at);
	if (override) {
		data.append("quick_search_override", "1");
	}
	postForge("/api/update-user-setting", data, function(_, err) {
		if (err) {
			printErrorStatus(err);
			return;
		}
		location.reload();
	});
}

function toggleRenameInput() {
	const input = document.getElementById("renameInput");
	if (input.classList.contains("nodisplay")) {
		input.classList.remove("nodisplay");
		const end = input.value.length;
		input.setSelectionRange(0, end);
		input.focus();
	} else {
		input.classList.add("nodisplay");
	}
}

function renameEntry(form) {
	const api = form.action;
	const data = new FormData(form)
	postForge(api, data, function(_, err) {
		if (err) {
			printErrorStatus(err);
			return;
		}
		location.href = data.get("new-name");
	})
	return false;
}

function updateThumbnail(thumb) {
	const now = new Date().getTime();
	if (thumb.dataset.lastUpload) {
		// Prevent Safari from firing this event twice.
		// TODO: resolve the base problem
		const last = Number(thumb.dataset.lastUpload);
		const d = now - last;
		if (d < 1000) {
			return;
		}
	}
	thumb.dataset.lastUpload = String(now);
	let action = "/api/add-thumbnail";
	if (thumb.classList.contains("exists")) {
		action = "/api/update-thumbnail";
	}
	const input = document.getElementById("updateThumbnailInput");
	const data = new FormData();
	const entryPath = thumb.closest(".entry").dataset.entryPath;
	data.append("path", entryPath);
	data.append("file", input.files[0]);
	postForge(action, data, function(_, err) {
		if (err) {
			printErrorStatus(err);
			return;
		}
		const img = thumb.querySelector(".thumbnailImg");
		img.src = "/thumbnail" + entryPath +  "?t=" + new Date().getTime();
		thumb.classList.remove("inherited");
		thumb.classList.add("exists");
		printStatus("done");
	})
}

function deleteThumbnail(thumb) {
	const entryPath = thumb.closest(".entry").dataset.entryPath;
	const data = new FormData();
	data.append("path", entryPath);
	postForge("/api/delete-thumbnail", data, function(_, err) {
		if (err) {
			thumb.parentElement.style.border = "1px solid #D72";
			printErrorStatus(err);
		}
		// the image is gone, reflect it to img tag (even if it will not visible).
		// TODO: inherit parent thumbnail
		const img = thumb.querySelector(".thumbnailImg");
		img.src = "";
		thumb.classList.remove("exists");
		printStatus("done");
	});
}

function updateFromPropertyPicker() {
	const popupHandle = document.querySelector(".popupHandle");
	const popup = document.querySelector("#updatePropertyPopup");
	const nameInput = popup.querySelector(".propertyPickerName");
	if (!nameInput.dataset.modified) {
		// updatePropertyPopup often exposed before propertyPickerValue has updated. (which I should fix)
		// prevent accidental update using previous info data.
		printErrorStatus("info not modified");
		return;
	}
	const valueInput = popup.querySelector(".propertyPickerValue");
	const ctg = nameInput.dataset.category;
	const prop = nameInput.value.trim();
	if (ctg == "" || prop == "") {
		return;
	}
	const mainDiv = document.querySelector(".main");
	const entPath = popup.dataset.entryPath;
	const sub = popup.dataset.sub;
	let selEnts = selectedEntries();
	if (selEnts.length == 0) {
		const thisEnt = document.querySelector(`.entry[data-entry-path="${popup.dataset.entryPath}"]`);
		selEnts = [thisEnt];
	}

	const paths = [];
	for (const ent of selEnts) {
		let path = ent.dataset.entryPath;
		if (sub != "") {
			if (ent.querySelector(`.grandSubEntry[data-sub="${sub}"]`) == null) {
				continue
			}
			path += "/" + sub;
		}
		paths.push(path);
	}
	if (prop == "*environ" || prop == "*access") {
		let api = "/api/update-entry-environs";
		if (prop == "*access") {
			api = "/api/update-entry-access-list";
		}
		const data = new FormData();
		for (const path of paths) {
			data.append("path", path);
		}
		data.append("value", valueInput.value);
		postForge(api, data, function(_, err) {
			if (err) {
				nameInput.dataset.error = "1";
				printErrorStatus(err);
				return;
			}
			if (popupHandle.classList.contains("infoTitle")) {
				popup.classList.remove("expose");
				popupHandle.classList.remove("popupHandle");
			} else {
				reloadPropertyPicker(popup, ctg, prop, false);
			}
			printStatus("done");
		});
		return;
	}
	const data = new FormData();
	for (const path of paths) {
		data.append("path", path);
	}
	data.append("name", prop);
	data.append("value", valueInput.value.trim());
	let url = "/api/update-" + ctg;
	if (ctg == "environ" || ctg == "access") {
		// the environ could be inherited.
		// update should add the info to the entry in that case.
		url = "/api/add-or-update-" + ctg;
	}
	postForge(url, data, function(_, err) {
		if (err) {
			nameInput.dataset.error = "1";
			printErrorStatus(err);
			return;
		}
		nameInput.dataset.error = "";
		nameInput.dataset.modified = "";
		// Only property has a batch API.
		if (ctg == "property") {
			const refreshPaths = [];
			for (const path of paths) {
				if (document.querySelector(`.info[data-entry-path='${path}'][data-category='property'][data-name='${prop}']`)) {
					refreshPaths.push(path);
				}
			}
			getProperties(refreshPaths, prop, function(props) {
				for (const p of props) {
					refreshInfoValue(p.Path, ctg, prop, p);
				}
			});
		} else {
			const dirEntry = document.querySelector(".dirEntry");
			const dirPath = dirEntry.dataset.entryPath;
			if (paths.includes(dirPath)) {
				const info = dirEntry.querySelector(`.info[data-entry-path='${dirPath}'][data-category='${ctg}'][data-name='${prop}']`);
				if (info) {
					const data = new FormData();
					data.append("path", dirPath);
					data.append("name", prop);
					postForge("/api/get-" + ctg, data, function(p, err) {
						if (err) {
							printErrorStatus(err);
							return;
						}
						refreshInfoValue(dirPath, ctg, prop, p);
					});
				}
			}
		}
		if (popupHandle.classList.contains("infoTitle")) {
			popup.classList.remove("expose");
			popupHandle.classList.remove("popupHandle");
		} else {
			reloadPropertyPicker(popup, ctg, prop, false);
		}
		printStatus("done");
	});
}

// escapeHTML escapes HTML special characters in a string.
function escapeHTML(s) {
	return s.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;").replaceAll("\"", "&quot;").replaceAll("'", "&#39;");
}

function refreshInfoValue(path, ctg, name, p) {
	// If you are going to modify this function,
	// You should also modify 'infoValueElement' handler function in page_handler.go.

	const infoElem = document.querySelector(`.info[data-entry-path='${path}'][data-category='${ctg}'][data-name='${name}']`);
	if (!infoElem) {
		return
	}
	const valueElem = infoElem.querySelector(".infoValue");
	valueElem.innerHTML = "";
	valueElem.classList.remove("invalid");
	const evaled = p.Eval;
	if (p.Type == "tag") {
		let show = "";
		const toks = path.split("/");
		if (toks.length != 1) {
			show = toks[1];
		}
		for (let line of evaled.split("\n")) {
			line = line.trim();
			const a = document.createElement("a");
			a.classList.add("tagLink");
			a.href = "/"+show+"?search="+p.Name+"="+encodeURIComponent(line)
			const text = document.createTextNode(line);
			a.appendChild(text);
			valueElem.appendChild(a);
		}
	} else if (p.Type == "entry_link") {
		for (const line of evaled.split("\n")) {
			const pth = line.trim();
			if (pth == "") {
				continue;
			}
			const a = document.createElement("a");
			a.classList.add("entryLink");
			a.href = pth
			const text = document.createTextNode(pth);
			a.appendChild(text);
			valueElem.appendChild(a);
		}
	} else if (p.Type == "search") {
		for (let line of evaled.split("\n")) {
			line = line.trim();
			const toks = line.split(/[|](.*)/s);
			const name = toks[0];
			const query = toks[1];
			const div = document.createElement("div");
			div.classList.add("searchLink");
			div.dataset.searchFrom = p.Path;
			div.dataset.searchQuery = query;
			div.innerText = name;
			valueElem.appendChild(div);
		}
	} else if (p.Type == "chat") {
		function conv(msg, d) {
			let output = "";
			const sep = "\n" + "|".repeat(d) + "* ";
			const chats = msg.split(sep)
			for (let i = 0; i < chats.length; i++) {
				const chat = chats[i];
				if (chat == "") {
					continue
				}
				const nextSep = "\n" + "|".repeat(d+1) + "* ";
				let idx = chat.indexOf(nextSep);
				if (idx < 0) {
					idx = chat.length;
				}
				const thisChat = chat.slice(0, idx);
				const replies = chat.slice(idx+nextSep.length);
				idx = thisChat.indexOf("\n");
				if (idx < 0) {
					console.log(thisChat);
					throw new Error("invalid chat data: a");
				}
				const head = thisChat.slice(0, idx);
				const body = thisChat.slice(idx+1);
				const toks = head.split(" ");
				if (toks.length != 3) {
					throw new Error("invalid chat data: b");
				}
				const who = toks[1];
				const when = toks[2];
				let open = "";
				if (d != 0) {
					open = "open";
				} else if (i == chats.length-1) {
					// last base chat should be shown
					open = "open";
				}
				output += "<details class='detailContent' " + open + ">"
				output += "<summary>"
				output += "<span class='convToCalled' data-user='" + escapeHTML(who) + "'>" + escapeHTML(CalledByName[who] ?? who) + "</span> "
				try {
					const d = new Date(when);
					if (isNaN(d.getTime())) {
						throw new Error("invalid chat data: c");
					}
					const year = d.getFullYear();
					const month = String(d.getMonth() + 1).padStart(2, '0');
					const day = String(d.getDate()).padStart(2, '0');
					output += `${year}-${month}-${day}`;
				} catch (e) {
					throw new Error("invalid chat data");
				}
				output += "</summary>"
				output += "<div class='detailContent'>"
				const lines = body.split("\n");
				for (const line of lines) {
					if (!line.startsWith("|".repeat(d+1) + " ")) {
						throw new Error("invalid chat data")
					}
					output += "<div>" + escapeHTML(line.slice(d+2)) + "</div>"
				}
				output += "</div>"
				if (replies != "") {
					output += conv(replies, d+1);
				}
				output += "</details>"
			}
			return output
		}
		try {
			valueElem.innerHTML = conv(evaled, 0);
		} catch (e) {
			valueElem.classList.add("invalid");
			valueElem.textContent = e.message + ": " + evaled;
		}
	} else {
		for (let line of evaled.split("\n")) {
			line = line.trim();
			if (line == "") {
				valueElem.innerHTML += "<br>"
				continue
			}
			const div = document.createElement("div");
			const text = document.createTextNode(line);
			div.appendChild(text);
			if (line.startsWith("/")) {
				div.classList.add("pathText");
			} else if (line.startsWith("https://")) {
				div.innerText = "";
				div.classList.add("externalLinkContainer");
				const icon = document.createElement("div");
				icon.classList.add("externalLinkIcon");
				div.appendChild(icon);
				const a = document.createElement("a");
				a.classList.add("externalLink");
				a.href = line;
				a.target = "_blank"; // open a new tab
				a.innerText = line.slice(8);
				div.appendChild(a);
			}
			valueElem.appendChild(div);
		}
	}

	// Look UpdatedAt to check it was actually updated.
	// It might not, if new value is same as the old one.
	const updated = new Date(p.UpdatedAt);
	const now = Date.now();
	const delta = (now - updated);
	const day = 24 * 60 * 60 * 1000;
	if (delta <= day) {
		const infoTitle = infoElem.querySelector(".infoTitle");
		const subEntryTop = infoElem.closest(".entry").querySelector(".subEntryTop");
		for (const dotParent of [infoTitle, subEntryTop]) {
			let d = dotParent.querySelector(".recentlyUpdatedDot");
			if (!d) {
				d = document.createElement("div");
				d.classList.add("recentlyUpdatedDot");
				dotParent.appendChild(d);
			}
		}
	}
}

function showCategoryInfos(ctg) {
	const cont = document.querySelector(".dirEntryBottom");
	if (cont.dataset.selectedCategory == ctg) {
		ctg = ""
	}
	cont.dataset.selectedCategory = ctg;
	const data = new FormData();
	data.append("update_entry_page_selected_category", "1")
	data.append("category", ctg)
	postForge("/api/update-user-setting", data, function(_, err) {
		if (err) {
			printErrorStatus(err);
			return;
		}
	});
}

let currentContextMenuLoader = null;

function printSelectionStatus() {
	const sel = selectedEntries();
	let what = "";
	const n = sel.length;
	if (n == 0) {
		what = "no entry";
	} else if (n == 1) {
		what = "1 entry";
	} else {
		what = String(n) + " entries";
	}
	printStatus(what + " selected");
}

function openDeleteEntryDialog(paths) {
	if (paths.length == 0) {
		printErrorStatus("no entry paths to delete");
		return;
	}
	const dlg = document.querySelector("#deleteEntryDialog");
	if (dlg.open) {
		return;
	}
	const proms = [];
	for (const path of paths) {
		const p = new Promise((resolve, reject) => {
			const data = new FormData();
			data.append("path", path);
			postForge("/api/count-all-sub-entries", data, function(num, err) {
				if (err) {
					reject(err);
					return;
				}
				resolve(path + " (+" + String(num) + ")");
			});
		});
		proms.push(p);
	}
	Promise.all(proms).then(function(values) {
		let ents = "1 selected entry";
		if (paths.length > 1) {
			ents = String(paths.length) + " selected entries";
		}
		let content = "Do you really want to delete " + ents + "?\nIt will also delete their sub entries.\n";
		for (const v of values) {
			content += "\n" + v;
		}
		dlg.querySelector(".content").innerText = content;
		if (!dlg.open) {
			dlg.showModal();
		}
	}).catch(function(err) {
		printErrorStatus(err);
		return;
	})
	const cancelBtn = dlg.querySelector(".cancelButton");
	cancelBtn.onclick = function() {
		dlg.close();
	}
	const confirmBtn = dlg.querySelector(".confirmButton");
	confirmBtn.onclick = function() {
		const data = new FormData();
		for (const path of paths) {
			data.append("path", path);
		}
		data.append("recursive", "1");
		postForge("/api/delete-entry", data, function(_, err) {
			if (err) {
				printErrorStatus(err);
				dlg.close();
				return;
			}
			location.reload();
		});
	}
}

// toggleUpdatePropertyPopup opens or closes updatePropertyPopup.
function toggleUpdatePropertyPopup(sel) {
	const forceProp = sel.classList.contains("infoTitle");
	let onWriting = false;
	const popup = document.querySelector("#updatePropertyPopup");
	const popupHandle = document.querySelector(".popupHandle");
	if (popupHandle) {
		popupHandle.classList.remove("popupHandle");
		if (sel == popupHandle) {
			// popup is already opened, close
			if (popup.classList.contains("expose")) {
				popup.classList.remove("expose");
				return;
			}
		}
	}
	sel.classList.add("popupHandle");
	const lastPopupHandle = document.querySelector(".lastPopupHandle");
	if (sel == lastPopupHandle) {
		onWriting = true;
	} else {
		// refresh contents
		if (lastPopupHandle) {
			lastPopupHandle.classList.remove("lastPopupHandle");
		}
		sel.classList.add("popupHandle");
		sel.classList.add("lastPopupHandle");
		const selEnt = sel.closest(".entry");
		const entPath = selEnt.dataset.entryPath;
		let ent = selEnt;
		let sub = "";
		const grandSubEnt = sel.closest(".grandSubEntry");
		if (grandSubEnt) {
			ent = grandSubEnt;
			sub = ent.dataset.sub;
		}
		let ctg = "property";
		let prop = LastPickedProperty[ent.dataset.entryType];
		let withStatus = false;
		const info = sel.closest(".info");
		if (info) {
			ctg = info.dataset.category;
			prop = info.dataset.name;
		} else {
			withStatus = true;
		}
		popup.dataset.entryPath = entPath;
		popup.dataset.sub = sub;
		// reset inner elements
		popup.dataset.entryType = ent.dataset.entryType;
		const menu = popup.querySelector(".selectStatusMenu");
		menu.innerHTML = "";
		menu.classList.add("hidden");
		if (withStatus) {
			const stats = PossibleStatus[ent.dataset.entryType];
			if (stats.length != 0) {
				for (const s of stats) {
					const item = document.createElement("div");
					item.dataset.value = s;
					item.classList.add("selectStatusMenuItem");
					const dot = document.createElement("div");
					dot.classList.add("selectStatusMenuItemDot");
					dot.classList.add("statusDot");
					dot.dataset.entryType = ent.dataset.entryType;
					dot.dataset.value = s;
					const val = document.createElement("div");
					val.classList.add("selectStatusMenuItemValue");
					let t = s;
					if (s == "") {
						t = "(none)";
						val.style.color = "#888888";
					}
					val.innerText = t;
					item.appendChild(dot);
					item.appendChild(val);
					menu.appendChild(item);
				}
				menu.classList.remove("hidden");
			}
		}
		const select = popup.querySelector(".propertyPickerName");
		select.dataset.building = "1";
		select.innerHTML = "";
		const props = Properties[ent.dataset.entryType].slice();
		props.push("*environ", "*access");
		if (!props.includes(prop)) {
			props.push(prop)
		}
		for (const p of props) {
			const opt = document.createElement("option");
			opt.value = p;
			const t = p || ">";
			opt.innerText = t;
			if (p == prop) {
				opt.selected = true;
			}
			select.appendChild(opt);
		}
		select.dataset.building = "";
		reloadPropertyPicker(popup, ctg, prop, forceProp);
	}
	if (onWriting || forceProp) {
		const pickerValue = popup.querySelector(".propertyPickerValue");
		setTimeout(function() {
			pickerValue.focus();
		}, 0);
	}
	// slight adjust of the popup position to make statusDots aligned.
	popup.style.removeProperty("right");
	const right = sel.closest(".right");
	const offset = offsetFrom(sel, right);
	const status = popup.querySelector(".selectStatusMenu");
	const picker = popup.querySelector(".propertyPicker");
	popup.style.left = String(offset.left) +"px";
	popup.style.top = String(offset.top + sel.offsetHeight) + "px";
	popup.insertBefore(status, picker); // default style
	popup.classList.add("expose");
	const value = popup.querySelector(".propertyPickerValue");
	value.style.width = value.dataset.oldWidth;
	// some times popup placed outside of window. prevent it.
	const bodyRect = document.body.getBoundingClientRect();
	const popupRect = popup.getBoundingClientRect();
	const valueRect = value.getBoundingClientRect();
	const bodyWidth = bodyRect.width - 30; // for left, right margin
	if (popupRect.width > bodyWidth) {
		const over = Math.floor(popupRect.width - bodyWidth);
		value.style.width = String(valueRect.width - over) + "px";
	}
	if (popupRect.right > bodyRect.right - 15) { // for right margin
		popup.style.removeProperty("left");
		popup.style.right = "15px";
	}
}

// autoComplete takes input tag and possible autocompleted values and label.
// It takes oncomplete function as an argument that will be called with user selected value.
// It will give oncomplete raw input value when it cannot find any item with the value.
// it returns clean function which unbind handlers for autoComplete of the input.
function autoComplete(input, labels, vals, oncomplete) {
	// Turn off browser's default autocomplete behavior.
	input.setAttribute("autocomplete", "off");
	let focus = -1;
	const oninput = function(event) {
		let search = input.value;
		if (input.contentEditable == "true") {
			search = input.innerText.trim();
			input.value = search;
		}
		if (search == "") {
			return;
		}
		const lsearch = search.toLowerCase();
		// reset focus on further input.
		focus = -1;
		const menuAt = getOffset(input);
		menuAt.top += input.getBoundingClientRect().height + 4;
		const menu = document.getElementById("userAutoCompleteMenu");
		menu.classList.add("invisible");
		menu.style.left = String(menuAt.left) + "px";
		menu.style.top = String(menuAt.top) + "px";
		menu.replaceChildren();
		const items = [];
		for (const [i, l] of labels.entries()) {
			const ll = l.toLowerCase();
			const matchStart = ll.indexOf(lsearch);
			if (matchStart == -1) {
				continue
			}
			const matchEnd = matchStart + lsearch.length;
			const pre = l.slice(0, matchStart);
			const match = l.slice(matchStart, matchEnd);
			const post = l.slice(matchEnd, l.length);
			const item = document.createElement("div");
			item.classList.add("userAutoCompleteItem");
			item.innerHTML = pre + "<strong>" + match + "</strong>" + post;
			item.dataset.label = labels[i];
			item.dataset.value = vals[i];
			menu.appendChild(item);
		}
		if (menu.children.length != 0) {
			menu.classList.remove("invisible");
		}
	}
	// Don't set input.onkeydown, it will swipe default (typing characters) behavior of input.
	const onkeydown = function(event) {
		if (input.contentEditable == "true") {
			if (event.key == "Enter") {
				event.preventDefault();
			}
		}
		if (event.key == "Control" || event.key == "Alt" || event.key == "Shift") {
			return;
		}
		const menu = document.getElementById("userAutoCompleteMenu");
		const items = menu.getElementsByClassName("userAutoCompleteItem");
		if (event.key == "Tab") {
			// Let the cursor move to another input.
			menu.replaceChildren();
			menu.classList.add("invisible");
			return;
		}
		deactivate(items);
		if (event.key == "ArrowDown") {
			event.preventDefault();
			focus++;
			if (focus == items.length) {
				focus = -1;
			} else {
				activate(items, focus);
			}
		} else if (event.key == "ArrowUp") {
			event.preventDefault();
			if (focus == -1) {
				focus = items.length;
			}
			focus--;
			if (focus != -1) {
				activate(items, focus);
			}
		} else if (event.key == "Enter") {
			const value = input.value;
			if (value == "") {
				oncomplete("");
				return;
			}
			if (items.length == 0) {
				menu.replaceChildren();
				menu.classList.add("invisible");
				focus = -1;
				return;
			}
			event.stopImmediatePropagation();
			event.preventDefault();
			if (focus == -1) {
				focus = 0;
			}
			oncomplete(items[focus].dataset.value);
			menu.replaceChildren();
			menu.classList.add("invisible");
			focus = -1;
		}
	}
	const onkeyup = function(event) {
		const menu = document.getElementById("userAutoCompleteMenu");
		if (input.value == "") {
			menu.replaceChildren();
			menu.classList.add("invisible");
		}
	}
	function deactivate(items) {
		for (const item of items) {
			item.classList.remove("active");
		}
	}
	function activate(items, focus) {
		if (items.length == 0) {
			return;
		}
		if (focus == -1) {
			return;
		}
		items[focus].classList.add("active");
	}
	input.addEventListener("input", oninput);
	input.addEventListener("keydown", onkeydown);
	input.addEventListener("keyup", onkeyup);
	// clean clears event handlers binded in this function.
	function clean() {
		input.removeEventListener("input", oninput);
		input.removeEventListener("keydown", onkeydown);
		input.removeEventListener("keyup", onkeyup);
	}
	return clean;
}

// cleanAutoComplete is a function clears autoComplete handlers binded to .propertyPickerValue.
// Feel not so good, but I couldn't think better way to clear it. At least for now.
let cleanAutoComplete = null;

function reloadPropertyPicker(popup, ctg, prop, forceProp) {
	const popupHandle = document.querySelector(".popupHandle");
	const nameInput = popup.querySelector(".propertyPickerName");
	const valueInput = popup.querySelector(".propertyPickerValue");
	const history = popup.querySelector(".propertyPickerHistory");
	const updateButton = popup.querySelector(".propertyPickerUpdateButton");
	nameInput.dataset.category = ctg;
	nameInput.dataset.value = prop;
	if (prop == "") {
		nameInput.dataset.error = "";
		nameInput.dataset.modified = "";
		valueInput.disabled = "1";
		valueInput.value = "";
		history.classList.add("hidden");
		return;
	}
	if (forceProp) {
		nameInput.disabled = true;
	} else {
		nameInput.disabled = false;
	}
	valueInput.disabled = "";
	updateButton.classList.remove("expose");
	history.classList.remove("hidden");
	const mainDiv = document.querySelector(".main");
	const entPath = popup.dataset.entryPath;
	let path = entPath;
	if (popup.dataset.sub != "") {
		path += "/" + popup.dataset.sub
	}
	const updateInputs = function(type, value) {
		if (cleanAutoComplete != null) {
			cleanAutoComplete();
			cleanAutoComplete = null;
		}
		nameInput.dataset.type = type;
		nameInput.dataset.error = "";
		nameInput.dataset.modified = "";
		valueInput.value = value;
	}
	if (ctg == "environ") {
		const data = new FormData();
		data.append("path", path)
		postForge("/api/entry-environs", data, function(envs, err) {
			if (err) {
				printErrorStatus(err);
				return;
			}
			for (const e of envs) {
				if (e.Name == prop) {
					updateInputs("environ", e.Value);
					break;
				}
			}
			printStatus("done");
		});
		return;
	} else if (ctg == "access") {
		const data = new FormData();
		data.append("path", path);
		postForge("/api/entry-access-list", data, function(accs, err) {
			if (err) {
				printErrorStatus(err);
				return;
			}
			const accessList = [];
			for (const a of accs) {
				if (a.Name == prop) {
					updateInputs("access", a.Value);
					break;
				}
			}
			printStatus("done");
		});
		return;
	} else if (prop == "*environ") {
		const data = new FormData();
		data.append("path", path)
		postForge("/api/entry-environs", data, function(envs, err) {
			if (err) {
				printErrorStatus(err);
				return;
			}
			const environs = [];
			for (const e of envs) {
				let l = e.Name + "=" + e.Value.replaceAll("\n", "\\\n");
				if (e.Path != path) {
					l = "~" + l;
				}
				environs.push(l);
			}
			environs.sort();
			updateInputs("environ", environs.join("\n"));
			printStatus("done");
		});
		return;
	} else if (prop == "*access") {
		const data = new FormData();
		data.append("path", path);
		postForge("/api/entry-access-list", data, function(accs, err) {
			if (err) {
				printErrorStatus(err);
				return;
			}
			const accessList = [];
			for (const a of accs) {
				let l = a.Name + "=" + a.Value;
				if (a.Path != path) {
					l = "~" + l;
				}
				accessList.push(l);
			}
			accessList.sort();
			updateInputs("access", accessList.join("\n"));
			printStatus("done");
		});
		return;
	} else {
		const data = new FormData();
		data.append("path", path)
		data.append("name", prop)
		postForge("/api/get-property", data, function(p, err) {
			if (err) {
				printErrorStatus(err);
				return;
			}
			updateInputs(p.Type, p.Value);
			if (nameInput.dataset.type == "user") {
				cleanAutoComplete = autoComplete(valueInput, AllUserLabels, AllUserNames, function(value) {
					valueInput.value = value;
					updateFromPropertyPicker();
				});
			}
			printStatus("done");
		});
	}
}

function closePropertyPopup() {
	const popup = document.querySelector("#updatePropertyPopup");
	if (!popup.classList.contains("expose")) {
		return false;
	}
	popup.classList.remove("expose");
	const popupHandle = document.querySelector(".popupHandle");
	popupHandle.classList.remove("popupHandle");
	return true;
}

function closeUserAutoCompleteMenu() {
	const userMenu = document.getElementById("userAutoCompleteMenu");
	if (userMenu.classList.contains("invisible")) {
		return false;
	}
	userMenu.replaceChildren();
	userMenu.classList.add("invisible");
	return true;
}

function closeInfoContextMenu() {
	if (currentContextMenuLoader == null) {
		return false;
	}
	const infoMenu = document.getElementById("infoContextMenu");
	infoMenu.classList.add("invisible");
	currentContextMenuLoader = null;
	return true;
}

function cancelGrandSubAdding() {
	const grandSubAdding = document.querySelector(".grandSubArea.adding");
	if (grandSubAdding == null) {
		return false;
	}
	const editable = grandSubAdding.querySelector(".grandSubAdderInput");
	editable.textContent = "";
	grandSubAdding.classList.remove("adding");
	return true;
}

function stepOutEditMode(blurActive) {
	const subEntArea = document.querySelector(".subEntryArea");
	if (!subEntArea.classList.contains("editMode")) {
		return false;
	}
	const selEnts = selectedEntries();
	if (selEnts.length == 0) {
		subEntArea.classList.remove("editMode");
		removeClass(subEntArea, "lastClicked");
		removeClass(subEntArea, "temporary");
		if (blurActive) {
			// blur focus on assigneeInput
			const edit = document.activeElement;
			if (edit.contentEditable == "true") {
				edit.blur();
				edit.innerText = edit.dataset.oldValue;
			}
		}
		printStatus("normal mode");
		return true;
	}
	for (const ent of selEnts) {
		ent.classList.remove("selected");
	}
	removeClass(subEntArea, "lastClicked");
	removeClass(subEntArea, "temporary");
	printStatus("no entry selected");
	return false;
}

function selectedEntries() {
	return Array.from(document.querySelectorAll(".subEntry.selected"));
}
