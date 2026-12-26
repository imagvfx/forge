"use strict";

window.onload = () => {
	const propertyPopupTrigger = ".statusDot, .subEntry, .infoTitle";
	let mousedownInPropertyPopup = false;
	document.onmousedown = (event) => {
		mousedownInPropertyPopup = event.target.closest("#updatePropertyPopup") != null;
	}
	document.onclick = (event) => {
		const startedInPropertyPopup = mousedownInPropertyPopup;
		mousedownInPropertyPopup = false;
		const inEditMode = document.querySelector(".entryArea").classList.contains("editMode");
		if (event.target.closest("dialog")) {
			return;
		}
		if (event.target.classList.contains("copyCurrentPathButton")) {
			const dirEntry = event.target.closest(".dirEntry");
			const ptxt = dirEntry.dataset.entryPath;
			const succeeded = () => {
				printStatus(`entry path copied: ${ptxt}`);
			}
			const failed = () => {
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
			const succeeded = () => {
				printStatus(`path copied: ${ptxt}`);
			}
			const failed = () => {
				printStatus("failed to copy path");
			}
			navigator.clipboard.writeText(ptxt).then(succeeded, failed);
			return;
		}
		if (event.target.classList.contains("searchLink")) {
			goSearch(event.target.dataset.searchQuery);
			return;
		}
		const propLink = event.target.closest(".tagLink, .keyshotLink, .assetLink");
		if (propLink) {
			let query = `${propLink.dataset.tagName}=${propLink.dataset.tagValue}`;
			if (propLink.classList.contains("keyshotLink")) {
				query = `keyshot=${propLink.dataset.entryPath}`;
			}
			if (propLink.classList.contains("assetLink")) {
				query = `asset=${propLink.dataset.entryPath}`;
			}
			searchProperty(query, event.shiftKey, hiddenTypeOf(propLink));
			return;
		}
		if (event.target.id == "infoHistoryLink") {
			const t = event.target;
			const info = t.closest(".info");
			const url = new URL("/logs", window.location.origin);
			url.searchParams.set("path", infoPath(info));
			url.searchParams.set("category", infoCategory(info));
			url.searchParams.set("name", info.dataset.name);
			window.location.href = url.toString();
			return;
		}
		const hideBtn = event.target.closest("#sideMenuHideButton");
		if (hideBtn) {
			const left = hideBtn.closest(".left");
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
			postForge("/api/update-user-setting", data, (_, err) => {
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
				showStatus.push({ status: s.dataset.status, temp: s.dataset.temp || "" });
			}
			let hadSelectedEntries = false;
			if (document.querySelector(".entry.selected")) {
				hadSelectedEntries = true;
			}
			const forTypes = document.querySelectorAll(".entryListForType");
			for (const forType of forTypes) {
				const typ = forType.dataset.entryType;
				for (const ent of forType.querySelectorAll(".entry")) {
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
					const temp = dot.dataset.temp || "";
					const matched = showStatus.some((s) => s.status == status && s.temp == temp);
					if (!matched) {
						ent.classList.add("hidden");
						ent.classList.remove("selected");
						continue;
					}
					ent.classList.remove("hidden");
				}
				// also handle containers when the user set the 'group by' option.
				let nTotal = 0;
				for (const cnt of forType.querySelectorAll(".entryListContainer")) {
					let n = 0;
					for (const ent of cnt.querySelectorAll(".entry")) {
						if (!ent.classList.contains("hidden")) {
							n++;
							nTotal++;
						}
					}
					const count = cnt.querySelector(".entryListFromCount");
					if (count) {
						count.textContent = `(${String(n)})`;
					}
					if (n == 0) {
						cnt.classList.add("hidden");
					} else {
						cnt.classList.remove("hidden");
					}
				}
				const bar = forType.querySelector(".entryTypeBar");
				const typeCount = bar.querySelector(".entryTypeCount");
				if (typeCount) {
					typeCount.textContent = `(${String(nTotal)})`;
				}
				if (nTotal == 0) {
					bar.classList.add("nodisplay");
				} else {
					bar.classList.remove("nodisplay");
				}
			}
			if (hadSelectedEntries) {
				printSelectionStatus();
			}
			return;
		}
		const options = event.target.closest(".entryListOptions");
		if (options) {
			let opt = event.target.closest(".entryListOption.viewOption");
			if (opt) {
				if (opt.dataset.value != "thumbnail") {
					opt.dataset.value = "thumbnail";
				} else {
					opt.dataset.value = "";
				}
				for (const ent of document.querySelectorAll(".entry")) {
					if (opt.dataset.value == "thumbnail") {
						ent.classList.remove("expanded");
					} else {
						ent.classList.add("expanded");
					}
				}
				const area = event.target.closest(".entryArea");
				area.dataset.view = opt.dataset.value;
				const data = new FormData();
				data.append("update_search_view", "1");
				data.append("view", opt.dataset.value);
				postForge("/api/update-user-setting", data, (_, err) => {
					if (err) {
						printErrorStatus(err);
						return;
					}
				});
				return;
			}
			opt = event.target.closest(".entryListOption.editModeOption");
			if (opt) {
				const subEntArea = document.querySelector(".entryArea");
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
			opt = event.target.closest(".entryListOption.expandPropertyOption");
			if (opt) {
				const subEntArea = document.querySelector(".entryArea");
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
				postForge("/api/update-user-setting", data, (_, err) => {
					if (err) {
						printErrorStatus(err);
						return;
					}
				});
				return;
			}
			opt = event.target.closest(".entryListOption.archivedOption");
			if (opt) {
				const data = new FormData();
				data.append("update_show_archived", "1");
				data.append("show", opt.dataset.value === "true" ? "false" : "true");
				postForge("/api/update-user-setting", data, (_, err) => {
					if (err) {
						printErrorStatus(err);
						return;
					}
					// The server leaves archived entries out of the list.
					location.reload();
				});
				return;
			}
			opt = event.target.closest(".entryListOption.thumbnailSizeOption");
			if (opt) {
				const area = document.querySelector(".entryArea");
				if (opt.dataset.value) {
					area.classList.remove("largeThumbnail");
					opt.dataset.value = "";
				} else {
					area.classList.add("largeThumbnail");
					opt.dataset.value = "1";
				}
				const data = new FormData();
				data.append("section", "entry_page");
				postForge("/api/ensure-user-data-section", data, (_, err) => {
					if (err) {
						printErrorStatus(err);
						return;
					}
					const d = new FormData();
					d.append("section", "entry_page");
					d.append("key", "large_thumbnail");
					d.append("value", opt.dataset.value);
					postForge("/api/set-user-data", d, (_, err) => {
						if (err) {
							printErrorStatus(err);
						}
					});
				});
				return;
			}
			opt = event.target.closest(".entryListOption.deleteEntryOption");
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
			postForge("/api/update-user-setting", data, (_, err) => {
				if (err) {
					printErrorStatus(err);
					return;
				}
			});
			return;
		}
		let expander = event.target.closest(".thumbnailViewExpander");
		if (expander) {
			const thisEnt = expander.closest(".entry");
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
		expander = event.target.classList.contains("entryListExpander");
		if (expander) {
			const cont = event.target.closest(".entryListContainer");
			let conts = [cont]
			if (event.shiftKey) {
				const area = event.target.closest(".entryArea");
				conts = area.querySelectorAll(".entryListContainer");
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
		const trigger = event.target.closest(propertyPopupTrigger);
		const popup = event.target.closest("#updatePropertyPopup");
		if (trigger != null) {
			hide = true;
			handlePropertyPopupTrigger(trigger, inEditMode);
		} else if (popup != null) {
			hide = true;
			const thisEnt = document.querySelector(`:is(.dirEntry, .entry)[data-entry-path="${popup.dataset.entryPath}"]`);
			const item = event.target.closest(".selectStatusMenuItem");
			if (item != null) {
				// change status when the user clicks .selectStatusMenuItem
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
				const targets = [];
				for (const ent of selectedEnts) {
					let path = ent.dataset.entryPath;
					let target = null;
					if (sub == "") {
						target = ent.querySelector(".statusDot");
					} else {
						target = ent.querySelector(`.subEntry[data-sub="${sub}"]`);
						path += `/${sub}`;
					}
					if (!target) {
						continue;
					}
					data.append("path", propertyPath(path, "status"));
					targets.push(target);
				}
				data.append("name", "status");
				data.append("value", item.dataset.value);
				postForge("/api/update-property", data, (changes, err) => {
					if (err) {
						printErrorStatus(err);
						return;
					}
					for (const target of targets) {
						target.dataset.value = item.dataset.value;
					}
					refreshChanges(changes);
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
					path += `/${popup.dataset.sub}`;
				}
				const prop = history.closest(".propertyPicker").querySelector(".propertyPickerName").dataset.value;
				let hash = "";
				if (path == document.querySelector(".dirEntry").dataset.entryPath) {
					hash = historyHash(shownInfo(prop));
				}
				window.location.href = `/logs?path=${path}&category=property&name=${prop}${hash}`;
			}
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
		// Labels are links outside of edit mode, and always in the dir entry.
		const labelLinks = !inEditMode || event.target.closest(".dirEntry") != null;
		const reviewerLabel = event.target.closest(".reviewerLabel");
		if (reviewerLabel != null && !(event.altKey || event.metaKey) && labelLinks) {
			goSearch(`type: reviewer=${reviewerLabel.dataset.reviewer}`);
			hide = true;
		}
		const dueLabel = event.target.closest(".dueLabel");
		if (dueLabel != null && !(event.altKey || event.metaKey) && labelLinks) {
			const due = dueLabel.dataset.due;
			let ent = dueLabel.closest(".dirEntry, .entry");
			const gs = dueLabel.closest(".subEntryItem");
			if (gs) {
				ent = gs.querySelector(".subEntry");
			}
			const entType = ent.dataset.entryType;
			goSearch(`type=${entType} due=${due}`);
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
		if (event.target.closest(".subEntryAdderLoader")) {
			const subEntryAdding = document.querySelector(".subEntryArea.adding");
			if (subEntryAdding != null) {
				subEntryAdding.classList.remove("adding");
			}
			const subEnt = event.target.closest(".entry");
			if (selectedEntries().length != 0 && !subEnt.classList.contains("selected")) {
				subEnt.classList.add("selected");
				printSelectionStatus();
			}
			const area = event.target.closest(".subEntryArea");
			const adder = subEntryAdder();
			if (!area.contains(adder)) {
				// Text typed for another entry should not follow the input.
				adder.querySelector(".subEntryAdderInput").textContent = "";
				event.target.closest(".subEntryAdderLoader").after(adder);
			}
			area.classList.add("adding");
			const input = area.querySelector(".subEntryAdderInput");
			// move the cursor to the end of the input content
			const sel = window.getSelection();
		    sel.selectAllChildren(input);
		    sel.collapseToEnd();
		} else if (event.target.closest(".subEntryAdder") == null) {
			if (cancelSubEntryAdding()) {
				hide = true;
			}
		}
		if (hide) {
			return;
		}
		if (event.target.closest("#searchInput, #downloadAsExcelButton, .entry, #footer") == null) {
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
	document.onkeydown = (event) => {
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
			if (cancelSubEntryAdding()) {
				hide = true;
			}
			if (closeAddVersionBox()) {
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
					// multiple events come in korean input mode
					return;
				}
				updateFromPropertyPicker();
				return;
			}
		}
		if (subEntArea.classList.contains("editMode")) {
			// key binding for edit mode
			// even in edit mode, text editing in user-editables shouldn't be interrupted.
			const userEditables = ["TEXTAREA", "INPUT"];
			if (userEditables.includes(event.target.tagName)) {
				return;
			}
			if (event.target.contentEditable == "true") {
				return;
			}
			if (ctrlPressed && event.code == "KeyA") {
				event.preventDefault();
				let selEnt = document.querySelector(".entry.selected");
				if (!selEnt) {
					const entTypes = document.querySelectorAll(".entryListForType");
					if (entTypes.length > 1) {
						printErrorStatus("please select at least one entry to determine entry type");
						return;
					}
					const first = document.querySelector(".entry:not(.hidden)");
					if (!first) {
						return;
					}
					selEnt = first;
				}
				const typeList = selEnt.closest(".entryListForType");
				for (const group of typeList.querySelectorAll(".entryListContainer")) {
					if (group.dataset.hide) {
						continue;
					}
					const ents = group.querySelectorAll(".entry:not(.hidden)");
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
				let selEnt = document.querySelector(".entry.selected");
				if (!selEnt) {
					const first = document.querySelector(".entry:not(.hidden)");
					if (!first) {
						return;
					}
					selEnt = first;
				}
				const typ = selEnt.dataset.entryType;
				const typeEnts = document.querySelectorAll(`.entry:not(.hidden)[data-entry-type="${typ}"]`);
				for (const ent of typeEnts) {
					if (ent.classList.contains("selected")) {
						ent.classList.remove("selected");
					} else {
						ent.classList.add("selected");
					}
				}
				removeClass(subEntArea, "lastClicked");
				removeClass(subEntArea, "temporary");
				const firstSel = document.querySelector(".entry.selected");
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
					query += ` ${ent.dataset.entryPath}`;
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
				const selected = document.querySelector(".entry.selected");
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

			const subEnt = copyable.closest(".entry");
			if (!subEnt || !copyable.dataset.copyKey) {
				const copyKey = copyable.dataset.copyKey || "data";
				writeCopiedText(copyable.dataset.entryPath, copyKey, null, copyable);
				return;
			}

			let selEnts = selectedEntries();
			if (selEnts.length == 0) {
				selEnts = document.querySelectorAll(".entry:hover");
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
				num = `${String(vals.length)} of ${String(selEnts.length)}`;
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
	document.onchange = (event) => {
		if (event.target.closest(".propertyPickerName")) {
			const popup = event.target.closest("#updatePropertyPopup");
			const nameInput = popup.querySelector(".propertyPickerName");
			if (nameInput.dataset.building) {
				// nameInput is being built. not a user event.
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
			// let the server remember it
			const data = new FormData();
			data.append("update_picked_property", "1");
			data.append("entry_type", entType);
			data.append("picked_property", prop);
			postForge("/api/update-user-setting", data, (_, err) => {
				if (err) {
					printErrorStatus(err);
					return;
				}
				reloadPropertyPicker(popup, "property", prop, false);
				printStatus("done");
			});
			return;
		}
		const opt = event.target.closest(".entryListOption.groupByOption");
		if (opt) {
			const data = new FormData();
			data.append("update_entry_group_by", "1");
			data.append("group_by", opt.value);
			postForge("/api/update-user-setting", data, (_, err) => {
				if (err) {
					printErrorStatus(err);
					return;
				}
				location.reload();
			});
			return;
		}
	}
	document.oninput = (event) => {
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
	searchTypeSelect.onchange = () => {
		searchTypeSelect.classList.remove("notEffected");
	}
	const searchForm = document.querySelector("#searchForm");
	searchForm.onsubmit = (event) => {
		// it will be handled by searchInput.onkeydown;
		event.preventDefault();
		return false;
	}
	const searchInput = document.querySelector("#searchInput");
	searchInput.onkeydown = (event) => {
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
				newQuery += ` ${toks.join(" ")}`
			}
			query = newQuery;
		}
		goSearch(query);
		return;
	}
	const searchButton = document.querySelector("#searchButton");
	searchButton.onclick = () => {
		const formData = new FormData(searchForm);
		const query = formData.get("search");
		goSearch(query);
		return;
	}
	const addQuickSearchForm = document.querySelector("#addQuickSearchForm");
	addQuickSearchForm.onsubmit = () => {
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
		postForge("/api/update-user-setting", data, (_, err) => {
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
		addExcelFile.onchange = () => {
			const addExcelForm = document.getElementById("addExcelForm");
			submitForm(addExcelForm);
		}
	}
	const updateExcelFile = document.getElementById("updateExcelFile");
	if (updateExcelFile != null) {
		updateExcelFile.onchange = () => {
			const updateExcelForm = document.getElementById("updateExcelForm");
			submitForm(updateExcelForm);
		}
	}
	const excelDateString = (d) => {
		function pad(n) {
			if (n < 10) {
				return `0${n.toString()}`;
			}
			return n.toString();
		}
		const ymd = [d.getFullYear(), pad(d.getMonth()+1), pad(d.getDate())].join("-");
		const hms = [pad(d.getHours()), pad(d.getMinutes()), pad(d.getSeconds())].join("-");
		const date = `${ymd}T${hms}`;
		return date;
	}
	const handleDownloadExcel = (req, name) => {
		if (req.status != 200) {
			const r = new FileReader();
			r.onload = () => {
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
		setTimeout(() => {
			URL.revokeObjectURL(downloadURL);
		}, 100)
	}
	const downloadAsExcelButton = document.getElementById("downloadAsExcelButton");
	if (downloadAsExcelButton != null) {
		downloadAsExcelButton.onclick = () => {
			let editMode = false;
			const subEntArea = document.querySelector(".entryArea");
			if (subEntArea.classList.contains("editMode")) {
				editMode = true;
			}
			const ents = document.querySelectorAll(".entry");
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
			req.onload = () => {
				let suffix = ""
				if (editMode) {
					suffix = "-selected";
				}
				const d = new Date();
				const name = `forge-${excelDateString(d)}${suffix}.xlsx`;
				handleDownloadExcel(req, name);
			}
			req.onerror = () => {
				printErrorStatus("network error occurred. please check whether the server is down.");
			}
		}
	}
	const backupAsExcelButton = document.getElementById("backupAsExcelButton");
	if (backupAsExcelButton != null) {
		backupAsExcelButton.onclick = () => {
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
			req.onload = () => {
				const d = new Date();
				const name = `forge-${excelDateString(d)}-backup.xlsx`;
				handleDownloadExcel(req, name);
			}
			req.onerror = () => {
				printErrorStatus("network error occurred. please check whether the server is down.");
			}
		}
	}
	const pinnedPaths = document.getElementsByClassName("pinnedPathLink");
	for (const pp of pinnedPaths) {
		pp.onclick = () => {
			window.location.href = pp.dataset.path;
		}
		bindReorderDrag(
			pp,
			"pinnedPathLink",
			"pinnedPathDropZone",
			"pinnedPathDeleteButton",
			(event, item, paths) => {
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
			(at) => {
				updatePinnedPath(pp.dataset.path, at);
			},
		);
	}
	const quickSearches = document.getElementsByClassName("quickSearchLink");
	for (const qs of quickSearches) {
		qs.onclick = () => {
			// for historical reasons, the data is encoded as a uri string
			const p = new URLSearchParams(qs.dataset.search);
			let query = "";
			if (p.get("search_entry_type")) {
				query += `type=${p.get("search_entry_type")}`;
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
			(event, item, searches) => {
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
			(at) => {
				updateQuickSearch(qs.dataset.key, at, false);
			},
		);
	}
	const subEntArea = document.querySelector(".entryArea");
	for (const dot of document.getElementsByClassName("subEntry")) {
		dot.onclick = (event) => {
			// go to the entry the dot is indicating.
			// *unless* the user wants to edit the entry in the current page.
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
	const subEntries = document.getElementsByClassName("entry");
	for (const ent of subEntries) {
		ent.onmousedown = (event) => {
			if (event.button != 0) {
				// not a left mouse button
				return;
			}
			if (event.target.closest(".searchLink, .tagLink, .keyshotLink, .assetLink, .entryLink")) {
				event.stopPropagation();
				event.preventDefault();
				// it's moving to another page
				return;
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
			// NOTE: ctrlKey and metaKey are also bound to see which is the better key binding.
			// I might eventually remove the altKey binding.
			if (event.altKey || event.ctrlKey || event.metaKey) {
				subEntArea.classList.add("editMode");
				printStatus("edit mode");
				alreadyHandled = true;
				return;
			}
			// Two conditions should be met to turn on editMode.
			// The user should hold the mouse down long enough,
			// and the mouse movement should be small. (to distinguish it from text selection)
			function matchMousedownId(n) {
				// Do not merge this function into the setTimeout function.
				// It will not work correctly because of the scope of mousedownId.
				return mousedownId == n
			}
			function distance(dx, dy) {
				return Math.sqrt(dx ** 2 + dy ** 2)
			}
			// ids aren't usually typed as float, but it's ok here.
			mousedownId = Math.random();
			const id = mousedownId;
			const x1 = event.clientX;
			const y1 = event.clientY;
			let x2 = x1;
			let y2 = y1;
			ent.onmousemove = (ev) => {
				x2 = ev.clientX;
				y2 = ev.clientY;
			}
			setTimeout(() => {
				ent.onmousemove = () => {}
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
		ent.onmouseup = () => {
			// The mouse could be released inside of ".statusDot, .infoTitle, .assigneeInput". It is ok.
			mousedownId = 0;
		}
		ent.onclick = (event) => {
			if (event.target.closest("a")) {
				// it will go to another page. keep this state.
				return;
			}
			if (
				document.querySelector("#updatePropertyPopup.expose") ||
				document.querySelector(".subEntryArea.adding")
			) {
				// close those first.
				// a bit clunky, as most logic is in document.onclick,
				// but entry selection is separate from that.
				return;
			}
			if (event.target.closest(`${propertyPopupTrigger}, .subEntryAdderLoader, .subEntryAdder, .assigneeInput, .pathText, .thumbnailViewExpander`) != null) {
				return;
			}
			if (!alreadyHandled && subEntArea.classList.contains("editMode")) {
				// check that the new entry has the same type as the selected entry, otherwise the selection cannot be expanded.
				const selEnt = document.querySelector(".entry.selected");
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
					const subEnts = document.getElementsByClassName("entry");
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
	pickedPropertyInput.onmousedown = () => {
		const rect = pickedPropertyInput.getBoundingClientRect();
		pickedPropertyInput.dataset.width = `${rect.width}px`;
		pickedPropertyInput.dataset.height = `${rect.height}px`;
	}
	pickedPropertyInput.onmouseup = () => {
		const rect = pickedPropertyInput.getBoundingClientRect();
		const width = `${rect.width}px`;
		const height = `${rect.height}px`;
		if (pickedPropertyInput.dataset.width == width && pickedPropertyInput.dataset.height == height) {
			return;
		}
		pickedPropertyInput.dataset.oldWidth = width;
		pickedPropertyInput.dataset.oldHeight = height;
		const w = width.slice(0, -2);
		const h = height.slice(0, -2);
		const size = `${w}x${h}`;
		const data = new FormData();
		data.append("update_picked_property_input_size", size);
		data.append("size", size);
		postForge("/api/update-user-setting", data, (_, err) => {
			if (err) {
				printErrorStatus(err);
				return;
			}
		});
	}
	const statusElems = document.querySelectorAll(".statusDot, .subEntry");
	for (const el of statusElems) {
		const label = document.getElementById("statusLabel");
		el.onmouseenter = () => {
			el.appendChild(label);
			label.textContent = el.dataset.value || "(none)";
			label.classList.remove("nodisplay");
			const right = el.closest(".right");
			const offset = offsetFrom(el, right);
			label.style.left = `${String(offset.left - 4)}px`;
			label.style.top = `${String(offset.top - label.offsetHeight - 3)}px`;
		}
		el.onmouseleave = () => {
			label.classList.add("nodisplay");
		}
	}
	const thumbs = document.getElementsByClassName('thumbnail');
	for (const thumb of thumbs) {
		thumb.onmouseenter = () => {
			thumb.appendChild(document.getElementById("updateThumbnailButton"));
			thumb.appendChild(document.getElementById("deleteThumbnailButton"));
		}
		thumb.ondragover = (event) => {
			event.stopPropagation();
			event.preventDefault();
			thumb.classList.add("prepareDrop");
		}
		thumb.ondragleave = (event) => {
			event.stopPropagation();
			event.preventDefault();
			thumb.classList.remove("prepareDrop");
		}
		thumb.ondrop = (event) => {
			event.stopPropagation();
			event.preventDefault();
			const thumbInput = document.getElementById("updateThumbnailInput");
			thumbInput.files = event.dataTransfer.files;
			updateThumbnail(thumb);
			thumb.classList.remove("prepareDrop");
		}
	}
	const thumbInput = document.getElementById("updateThumbnailInput");
	thumbInput.onchange = (event) => {
		event.stopPropagation();
		event.preventDefault();
		const thumb = thumbInput.closest(".thumbnail");
		updateThumbnail(thumb);
	}
	const delThumbButton = document.getElementById("deleteThumbnailButton");
	delThumbButton.onclick = (event) => {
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
		input.textContent = called;
		input.value = called;
		input.dataset.oldValue = called;
		input.onfocus = () => {
			if (input.closest(".dirEntry")) {
				// The dir entry is editable outside of edit mode, like its infos.
				return;
			}
			const editMode = subEntArea.classList.contains("editMode");
			if (!editMode) {
				input.blur();
			}
		}
		autoComplete(input, AllUserLabels, AllUserNames, (value) => {
			const thisEnt = input.closest(".dirEntry, .entry");
			let selectedEnts = [];
			if (thisEnt.classList.contains("entry")) {
				// The dir entry is not selected along with the entries.
				selectedEnts = selectedEntries();
			}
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
			for (const ent of selectedEnts) {
				data.append("path", ent.dataset.entryPath);
			}
			data.append("name", "assignee");
			data.append("value", value);
			postForge("/api/update-property", data, (_, err) => {
				if (err) {
					printErrorStatus(err);
					return;
				}
				const called = CalledByName[value];
				for (const ent of selectedEnts) {
					const inp = ent.getElementsByClassName("assigneeInput")[0];
					inp.dataset.oldValue = called;
					inp.value = called;
					inp.textContent = called;
				}
				printStatus("done");
			});
		});
	}
	const infoSelectors = document.getElementsByClassName("infoSelector");
	for (const s of infoSelectors) {
		const tgl = s.closest(".infoCategoryToggle");
		s.onclick = () => {
			showCategoryInfos(tgl.dataset.category);
		}
	}
	const infoContextMenuLoaders = document.getElementsByClassName("infoContextMenuLoader");
	for (const loader of infoContextMenuLoaders) {
		loader.onclick = (event) => {
			event.stopPropagation();
			event.preventDefault();
			const ent = loader.closest(".dirEntry, .entry");
			const info = loader.closest(".info");
			if (info == null) {
				console.log("info not found");
				return;
			}
			const ctg = infoCategory(info);
			const infoHistoryPage = `/logs?path=${historyPath(info)}&category=${ctg}&name=${info.dataset.name}`;
			if (ctg == "property") {
				location.href = infoHistoryPage + historyHash(info);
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
			if (ctg == "property") {
				infoDelete.classList.add("nodisplay");
			}
			if (ctg == "environ" && infoPath(info) != ent.dataset.entryPath) {
				infoDelete.classList.add("nodisplay");
			}
			infoDelete.onclick = (ev) => {
				ev.preventDefault();
				const dlg = document.querySelector("#deleteInfoDialog");
				dlg.querySelector(".title").textContent = `Delete ${ctg.charAt(0).toUpperCase()}${ctg.substring(1)}`;
				dlg.querySelector(".content").textContent = `Do you really want to delete '${info.dataset.name}' ${ctg}?`
				dlg.showModal();
				const cancelBtn = dlg.querySelector(".cancelButton");
				cancelBtn.onclick = () => {
					dlg.close();
				}
				const confirmBtn = dlg.querySelector(".confirmButton");
				confirmBtn.onclick = () => {
					const api = `/api/delete-${ctg}`;
					const data = new FormData();
					data.append("path", infoPath(info));
					data.append("name", info.dataset.name);
					postForge(api, data, (_, err) => {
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
			menu.style.left = `${x}px`;
			menu.style.top = `${y}px`;
			currentContextMenuLoader = loader;
		}
	}
	const addSubEntForms = document.querySelectorAll(".addEntryForm");
	for (const form of addSubEntForms) {
		form.onsubmit = () => {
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
				const path = `${parent}/${name}`;
				data.append("path", path);
				data.append("type", type);
			}
			postForge("/api/add-entry", data, (_, err) => {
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
			el.textContent = ddayForm(n);
		}
	}
	const scrollToTop = document.querySelector("#scrollToTop");
	scrollToTop.onmouseenter = () => {
		scrollToTop.classList.add("reveal");
		scrollToTop.style.opacity = 1;
	}
	scrollToTop.onmouseleave = () => {
		scrollToTop.classList.remove("reveal");
		scrollToTop.style.opacity = scrollToTopOpacity();
	}
	window.onscroll = () => {
		if (scrollToTop.classList.contains("reveal")) {
			scrollToTop.style.opacity = 1;
		} else {
			scrollToTop.style.opacity = scrollToTopOpacity();
		}
	}
	scrollToTop.style.opacity = scrollToTopOpacity();
	loadLinkedEntryStatus(".assetLink", ".assetStatus");
	loadLinkedEntryStatus(".keyshotLink", ".keyshotStatus");
	initInfos(document);
}

// initInfos sets up the info elements under root.
function initInfos(root) {
	const entryInfoTops = root.querySelectorAll(".entryInfoTop");
	for (const top of entryInfoTops) {
		top.onmouseenter = () => {
			top.appendChild(document.getElementById("infoHistoryLink"));
		}
	}
}

function loadLinkedEntryStatus(linkSelector, dotSelector) {
	for (const link of document.querySelectorAll(linkSelector)) {
		getEntry(
			link.dataset.entryPath,
			(ent) => {
				const dot = link.querySelector(dotSelector);
				dot.dataset.entryType = ent.Type;
				const status = ent.Property.status;
				if (status) {
					dot.dataset.value = status.Value;
				}
			},
			(err) => {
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
		EntryCache[path] = new Promise((resolve, reject) => {
			const data = new FormData();
			data.append("path", path);
			postForge("/api/get-entry", data, (ent, err) => {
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
	postForge("/api/get-properties", data, (props, err) => {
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
		show = `${show.slice(0, 50)}...`;
	}
	const onwrite = () => {
		if (countInfo) {
			printStatus(`${label} copied from ${countInfo} entries: ${show}`);
		} else {
			printStatus(`${label} copied: ${show}`);
		}
		if (highlightElem) {
			highlightElem.classList.add("highlight");
			setTimeout(() => {
				highlightElem.classList.remove("highlight");
			}, 500);
		}
	};
	const onfail = () => {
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
			if (ent.querySelector(`.subEntry[data-sub="${sub}"]`) == null) {
				continue;
			}
			path += `/${sub}`;
		}
		paths.push(propertyPath(path, prop));
	}
	getProperties(paths, prop, (props) => {
		const text = props.map((p) => p.Eval).join("\n");
		let label = prop;
		if (sub != "") {
			label = `${sub} ${prop}`;
		}
		let countInfo = String(props.length);
		if (props.length != targetEnts.length) {
			countInfo += ` of ${String(targetEnts.length)}`;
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
		printStatus(`not support copy: ${prop}`);
		return;
	}
	const entPath = popup.dataset.entryPath;
	if (ctg == "environ" || ctg == "access") {
		// Opened from a single environ or access item in .dirEntryInfo.
		const api = ctg == "environ" ? "/api/entry-environs" : "/api/entry-access-list";
		const data = new FormData();
		data.append("path", entPath);
		postForge(api, data, (items, err) => {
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
	const thisEnt = document.querySelector(`:is(.dirEntry, .entry)[data-entry-path="${entPath}"]`);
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
	const ctg = infoCategory(info);
	const prop = info.dataset.name;
	const subEnt = info.closest(".entry");
	if (!subEnt) {
		const data = new FormData();
		data.append("path", infoPath(info));
		data.append("name", prop);
		postForge(`/api/get-${ctg}`, data, (res, err) => {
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

window.onpageshow = () => {
	const thumbnailImgs = document.getElementsByClassName("thumbnailImg");
	for (const img of thumbnailImgs) {
		if ((window.getComputedStyle(img).visibility == "visible") && (img.naturalWidth == 0)) {
			// TODO: The following explanation doesn't seem true anymore. Check again if we can delete this code.
			//
			// This means we uploaded the thumbnail, but it doesn't show properly
			// as we came to this page with the browser's back button.
			// Interestingly the "?t=current-time" part is gone, at least in firefox.
			// It makes the browser use the old 'not found' cache.
			img.src = `${img.src.split("?")[0]}?t=${Date.now()}`;
		}
	}
}

function submitForm(form) {
	printStatus("updating...")
	const req = new XMLHttpRequest();
	req.open(form.method, form.action);
	req.send(new FormData(form));
	req.onload = () => {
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
	req.onerror = () => {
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
		// the user might have changed search_entry_type.
		// in an '&' search, the search type should not change.
		const sel = document.querySelector("#searchTypeSelect");
		p.set("search_entry_type", sel.value)
	}
	p.set("search", query);
	const area = document.querySelector("#searchArea");
	location.href = `${area.dataset.searchFrom}?${p.toString()}`;
}

// hiddenTypeOf returns the type of the entries elem belongs to, if it is hidden.
// A search has to have that type to find them.
// The tags above the list belong to all of the listed entries.
function hiddenTypeOf(elem) {
	const hiddenTypes = document.querySelector(".main").dataset.hiddenTypes.split(" ");
	const ent = elem.closest(".entry, .dirEntry") || document.querySelector(".entry");
	const typ = ent?.dataset.entryType;
	return hiddenTypes.includes(typ) ? typ : "";
}

// searchProperty searches entries only with the query.
// When add is true, it adds the query to the current search instead.
// It adds typ to the search too, unless it is empty or the search has a type.
function searchProperty(query, add, typ) {
	const area = document.querySelector("#searchArea");
	const url = new URL(area.dataset.searchFrom, window.location.origin);
	if (add) {
		url.search = window.location.search;
	}
	const p = url.searchParams;
	// search_query is for legacy urls, and the server prefers it over search.
	const current = p.get("search_query") || p.get("search") || "";
	p.delete("search_query");
	const words = current.split(" ").filter((w) => w);
	if (typ && !words.some((w) => /^type[=:]/.test(w))) {
		words.push(`type=${typ}`);
	}
	if (!words.includes(query)) {
		words.push(query);
	}
	p.set("search", words.join(" "));
	window.location.href = url.toString();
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
	return `D${c}${t}`;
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
	const findItemIndex = (items) => {
		for (let i = 0; i < items.length; i++) {
			if (items[i] == item) {
				return i;
			}
		}
		return -1;
	}
	item.ondragstart = (event) => {
		event.dataTransfer.effectAllowed = "move";
		const zone = document.getElementById(zoneId);
		zone.ondragover = (event) => {
			event.preventDefault();
			event.dataTransfer.dropEffect = "move";
			moveOnDragOver(event, item, document.getElementsByClassName(itemClass));
		}
		zone.ondragleave = (event) => {
			event.preventDefault();
			event.dataTransfer.dropEffect = "none";
		}
		zone.ondrop = () => {
			const at = findItemIndex(document.getElementsByClassName(itemClass));
			if (at == -1) {
				console.log(`unable to find drop target from ${itemClass}`);
				return;
			}
			onSave(at);
		}
		const del = document.getElementById(delBtnId);
		del.classList.remove("nodisplay");
		del.ondragenter = (ev) => {
			ev.preventDefault();
			ev.dataTransfer.dropEffect = "move";
			del.classList.add("prepareDrop");
		}
		del.ondragover = (ev) => {
			ev.preventDefault();
			ev.dataTransfer.dropEffect = "move";
			del.classList.add("prepareDrop");
		}
		del.ondragleave = (ev) => {
			ev.preventDefault();
			ev.dataTransfer.dropEffect = "none";
			del.classList.remove("prepareDrop");
		}
		del.ondrop = (ev) => {
			ev.preventDefault();
			ev.stopPropagation();
			onSave(-1);
		}
	}
	item.ondragend = (event) => {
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
			console.log(`unable to find drop target from ${itemClass}`);
			return;
		}
		const origIdx = parseInt(item.dataset.idx, 10);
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
	postForge("/api/update-user-setting", data, (_, err) => {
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
	postForge("/api/update-user-setting", data, (_, err) => {
		if (err) {
			printErrorStatus(err);
			return;
		}
		location.reload();
	});
}

window.toggleRenameInput = () => {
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

window.renameEntry = (form) => {
	const api = form.action;
	const data = new FormData(form)
	postForge(api, data, (_, err) => {
		if (err) {
			printErrorStatus(err);
			return;
		}
		location.href = data.get("new-name");
	})
	return false;
}

function updateThumbnail(thumb) {
	const now = Date.now();
	if (thumb.dataset.lastUpload) {
		// Prevent Safari from firing this event twice.
		// TODO: fix the root cause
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
	const entryPath = thumb.closest(".dirEntry, .entry").dataset.entryPath;
	data.append("path", entryPath);
	data.append("file", input.files[0]);
	postForge(action, data, (_, err) => {
		if (err) {
			printErrorStatus(err);
			return;
		}
		const img = thumb.querySelector(".thumbnailImg");
		img.src = `/thumbnail${entryPath}?t=${Date.now()}`;
		thumb.classList.remove("inherited");
		thumb.classList.add("exists");
		printStatus("done");
	})
}

function deleteThumbnail(thumb) {
	const entryPath = thumb.closest(".dirEntry, .entry").dataset.entryPath;
	const data = new FormData();
	data.append("path", entryPath);
	postForge("/api/delete-thumbnail", data, (_, err) => {
		if (err) {
			thumb.parentElement.classList.add("deleteError");
			printErrorStatus(err);
		}
		// the image is gone, so update the img tag too (even if it will not be visible).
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
		// updatePropertyPopup is often shown before propertyPickerValue is updated. (which I should fix)
		// prevent an accidental update with the previous info data.
		printErrorStatus("info not modified");
		return;
	}
	const valueInput = popup.querySelector(".propertyPickerValue");
	const ctg = nameInput.dataset.category;
	const prop = nameInput.value.trim();
	if (ctg == "" || prop == "") {
		return;
	}
	const sub = popup.dataset.sub;
	let selEnts = selectedEntries();
	if (selEnts.length == 0) {
		const thisEnt = document.querySelector(`:is(.dirEntry, .entry)[data-entry-path="${popup.dataset.entryPath}"]`);
		selEnts = [thisEnt];
	}

	const paths = [];
	for (const ent of selEnts) {
		let path = ent.dataset.entryPath;
		if (sub != "") {
			if (ent.querySelector(`.subEntry[data-sub="${sub}"]`) == null) {
				continue
			}
			path += `/${sub}`;
		}
		if (ctg == "property") {
			path = propertyPath(path, prop);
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
		postForge(api, data, (_, err) => {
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
	let url = `/api/update-${ctg}`;
	if (ctg == "environ" || ctg == "access") {
		// the environ could be inherited.
		// update should add the info to the entry in that case.
		url = `/api/add-or-update-${ctg}`;
	}
	postForge(url, data, (changes, err) => {
		if (err) {
			nameInput.dataset.error = "1";
			printErrorStatus(err);
			return;
		}
		nameInput.dataset.error = "";
		nameInput.dataset.modified = "";
		const refreshPaths = paths.filter((path) => findInfo(path, ctg, prop));
		refreshInfoValues(refreshPaths, ctg, prop);
		if (ctg == "property") {
			refreshChanges(changes.filter((c) => c.Name != prop || !paths.includes(c.Path)));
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

// refreshChanges updates the infos and the status colors on the page for the changed properties.
function refreshChanges(changes) {
	const pathsByName = {};
	for (const c of changes) {
		if (c.Name == "status") {
			const path = `[data-entry-path="${c.Path}"]`;
			const elems = document.querySelectorAll(`.statusDot${path}, .entry${path} .statusDot, .subEntry${path}`);
			for (const el of elems) {
				el.dataset.value = c.Value;
			}
		}
		if (findInfo(c.Path, "property", c.Name)) {
			pathsByName[c.Name] ??= [];
			pathsByName[c.Name].push(c.Path);
		}
	}
	for (const name in pathsByName) {
		refreshInfoValues(pathsByName[name], "property", name);
	}
}

// refreshInfoValues replaces the value of an info at each path with the one rendered by the server.
function refreshInfoValues(paths, ctg, name) {
	if (paths.length == 0) {
		return;
	}
	const data = new FormData();
	for (const path of paths) {
		data.append("path", path);
	}
	data.append("category", ctg);
	data.append("name", name);
	postForge("/api/render-info-values", data, (vals, err) => {
		if (err) {
			printErrorStatus(err);
			return;
		}
		for (const v of vals) {
			refreshInfoValue(v.Path, ctg, name, v);
		}
	});
}

// shownInfo returns the info of a property at the top of the page, for the version shown.
function shownInfo(name) {
	return document.querySelector(`.dirEntryInfo:not(.nodisplay)[data-category="property"][data-name="${name}"]`);
}

// propertyPath returns the path of the entry that has a property of the entry on the page.
// It is that of the shown version for a property of versions.
function propertyPath(path, name) {
	if (path != document.querySelector(".dirEntry")?.dataset.entryPath) {
		return path;
	}
	return shownInfo(name)?.dataset.entryPath || path;
}

// infoPath returns the path of the entry the info belongs to.
// .entryInfo leaves it out to keep the page small, so it is read from .entry.
function infoPath(info) {
	if (info.classList.contains("entryInfo")) {
		return info.closest(".entry").dataset.entryPath;
	}
	return info.dataset.entryPath;
}

// historyPath returns the path of the entry whose history to show for the info.
// For a property of versions it is the entry on the page, whose history has all of them.
function historyPath(info) {
	if (info.matches(".dirEntryInfo[data-category='property']")) {
		return info.closest(".dirEntry").dataset.entryPath;
	}
	return infoPath(info);
}

// historyHash returns the url hash that opens the history at the past version of the info.
// It is empty when the info is not of a past version.
function historyHash(info) {
	const version = info?.dataset.pastVersion;
	if (!version) {
		return "";
	}
	return `#version-${encodeURIComponent(version)}`;
}

// infoCategory returns the category of the info.
// .entryInfo leaves it out, as it is always a property.
function infoCategory(info) {
	if (info.classList.contains("entryInfo")) {
		return "property";
	}
	return info.dataset.category;
}

// findInfo finds the info element of an entry.
function findInfo(path, ctg, name) {
	const info = document.querySelector(`.info[data-entry-path='${path}'][data-category='${ctg}'][data-name='${name}']`);
	if (info) {
		return info;
	}
	if (ctg != "property") {
		return null;
	}
	return document.querySelector(`.entry[data-entry-path='${path}'] .entryInfo[data-name='${name}']`);
}

// refreshInfoValue puts the rendered value v into the info element.
function refreshInfoValue(path, ctg, name, v) {
	const infoElem = findInfo(path, ctg, name);
	if (!infoElem) {
		return
	}
	refreshInfoElem(infoElem, v);
	// A version is shown both at the top and in the list.
	const inList = document.querySelector(`.entry[data-entry-path='${path}'] .entryInfo[data-name='${name}']`);
	if (ctg == "property" && inList && inList != infoElem) {
		refreshInfoElem(inList, v);
	}
}

function refreshInfoElem(infoElem, v) {
	const valueElem = infoElem.querySelector(".infoValue");
	if (valueElem) {
		valueElem.outerHTML = v.HTML;
	} else {
		// .entryInfo skips the element for an empty value.
		infoElem.insertAdjacentHTML("beforeend", v.HTML);
	}
	initInfos(infoElem);
	// Look at UpdatedAt to check if it was actually updated.
	// It might not be, if the new value is the same as the old one.
	const updated = new Date(v.UpdatedAt);
	const now = Date.now();
	const delta = (now - updated);
	const day = 24 * 60 * 60 * 1000;
	if (delta <= day) {
		const infoTitle = infoElem.querySelector(".infoTitle");
		const entryTop = infoElem.closest(".dirEntry, .entry").querySelector(".entryTop");
		for (const dotParent of [infoTitle, entryTop]) {
			if (!dotParent) {
				// .dirEntry doesn't have .entryTop.
				continue;
			}
			let d = dotParent.querySelector(".recentlyUpdatedDot");
			if (!d) {
				d = document.createElement("div");
				d.classList.add("recentlyUpdatedDot");
				// Keep it where the template puts it, before the history link or the archived mark.
				const next = dotParent.querySelector(":scope > #infoHistoryLink, :scope > .archivedIcon");
				dotParent.insertBefore(d, next);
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
	postForge("/api/update-user-setting", data, (_, err) => {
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
		what = `${String(n)} entries`;
	}
	printStatus(`${what} selected`);
}

// showVersion shows the values of a version, which are already in the page.
// Values that do not belong to versions stay as they are.
window.showVersion = (name) => {
	for (const v of document.querySelectorAll(".entryVersion")) {
		v.classList.toggle("selected", v.dataset.version == name);
	}
	for (const link of document.querySelectorAll(".pathVersion")) {
		link.classList.toggle("nodisplay", link.dataset.version != name);
	}
	const pastNames = new Set();
	for (const elem of document.querySelectorAll("[data-past-version]")) {
		const show = elem.dataset.pastVersion == name;
		elem.classList.toggle("nodisplay", !show);
		if (show && elem.dataset.name) {
			pastNames.add(elem.dataset.name);
		}
	}
	for (const info of document.querySelectorAll(`.dirEntryInfo[data-category="property"]:not(.pastInfo)`)) {
		info.classList.toggle("nodisplay", pastNames.has(info.dataset.name));
	}
	const main = document.querySelector(".main");
	main.classList.toggle("pastVersion", pastNames.size != 0);
	main.classList.toggle("currentVersion", document.querySelector(".entryVersion.current.selected") != null);
}

// pickVersion shows a version, or takes the page back to how it was opened
// when the version is already picked.
window.pickVersion = (name) => {
	const picked = document.querySelector(".pathVersion:not(.nodisplay)");
	if (picked?.dataset.version != name) {
		showVersion(name);
		return;
	}
	showVersion("");
	document.querySelector(".entryVersion.current")?.classList.add("selected");
	document.querySelector(".entryVersions").classList.remove("active");
}

// addVersion adds a version, and shows it after loading the page again.
// The entry stays on its current version until the new one is filled in.
window.addVersion = (form) => {
	const path = form.elements.path.value;
	const version = form.elements.version.value.trim();
	const data = new FormData();
	data.set("path", `${path}/${version}`);
	data.set("type", form.elements.type.value);
	postForge("/api/add-entry", data, (_, err) => {
		if (err) {
			printErrorStatus(err);
			return;
		}
		sessionStorage.setItem("addedVersion", JSON.stringify([path, version]));
		location.href = path;
	});
	return false;
}

// A click on a version lets the keys move from it, until a click elsewhere.
document.addEventListener("click", (event) => {
	const onVersion = event.target.closest(".entryVersion") != null;
	document.querySelector(".entryVersions")?.classList.toggle("active", onVersion);
}, true);

// Left and right keys show the previous and next version.
document.addEventListener("keydown", (event) => {
	if (event.key != "ArrowLeft" && event.key != "ArrowRight") {
		return;
	}
	if (event.ctrlKey || event.altKey || event.shiftKey || event.metaKey) {
		return;
	}
	if (event.target.closest("input, textarea, select, [contenteditable]")) {
		return;
	}
	if (document.querySelector("#updatePropertyPopup.expose, dialog[open]")) {
		return;
	}
	const selected = document.querySelector(".entryVersions.active .entryVersion.selected");
	const next = event.key == "ArrowLeft" ? selected?.previousElementSibling : selected?.nextElementSibling;
	if (next?.classList.contains("entryVersion")) {
		event.preventDefault();
		showVersion(next.dataset.version);
	}
});

const addVersionBox = document.querySelector(".addVersion");
if (addVersionBox) {
	const form = addVersionBox.querySelector("form");
	addVersionBox.addEventListener("toggle", () => {
		if (addVersionBox.open) {
			form.elements.version.select();
		} else {
			form.reset();
		}
	});
	document.addEventListener("click", (event) => {
		if (!addVersionBox.contains(event.target)) {
			addVersionBox.open = false;
		}
	}, true);
}

function closeAddVersionBox() {
	if (!addVersionBox?.open) {
		return false;
	}
	addVersionBox.open = false;
	return true;
}

// switchVersion makes a version the current one.
window.switchVersion = (path, version) => {
	const data = new FormData();
	data.set("path", path);
	data.set("name", "version");
	data.set("value", version);
	postForge("/api/update-property", data, (_, err) => {
		if (err) {
			printErrorStatus(err);
			return;
		}
		location.href = path;
	});
}

if (sessionStorage.getItem("addedVersion")) {
	const [path, version] = JSON.parse(sessionStorage.getItem("addedVersion"));
	sessionStorage.removeItem("addedVersion");
	if (document.querySelector(".dirEntry")?.dataset.entryPath == path) {
		showVersion(version);
		document.querySelector(".entryVersions")?.classList.add("active");
	}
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
			postForge("/api/count-all-sub-entries", data, (num, err) => {
				if (err) {
					reject(err);
					return;
				}
				resolve(`${path} (+${String(num)})`);
			});
		});
		proms.push(p);
	}
	Promise.all(proms).then((values) => {
		let ents = "1 selected entry";
		if (paths.length > 1) {
			ents = `${String(paths.length)} selected entries`;
		}
		let content = `Do you really want to delete ${ents}?\nIt will also delete their sub entries.\n`;
		for (const v of values) {
			content += `\n${v}`;
		}
		const contentEl = dlg.querySelector(".content");
		contentEl.textContent = content;
		if (!dlg.open) {
			dlg.showModal();
		}
	}).catch((err) => {
		printErrorStatus(err);
		return;
	})
	const cancelBtn = dlg.querySelector(".cancelButton");
	cancelBtn.onclick = () => {
		dlg.close();
	}
	const confirmBtn = dlg.querySelector(".confirmButton");
	confirmBtn.onclick = () => {
		const data = new FormData();
		for (const path of paths) {
			data.append("path", path);
		}
		data.append("recursive", "1");
		postForge("/api/delete-entry", data, (_, err) => {
			if (err) {
				printErrorStatus(err);
				dlg.close();
				return;
			}
			location.reload();
		});
	}
}

// handlePropertyPopupTrigger handles a click on a property popup trigger.
function handlePropertyPopupTrigger(trigger, inEditMode) {
	// Selection works at the .entry level; .subEntry resolves to its parent .entry,
	// and toggleUpdatePropertyPopup checks .subEntry separately.
	const thisEnt = trigger.closest(".dirEntry, .entry");
	if (thisEnt.classList.contains("entry")) {
		if (!inEditMode) {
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
	const err = toggleUpdatePropertyPopup(trigger);
	if (err) {
		printErrorStatus(err);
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
			// the popup is already open, close it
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
		const selEnt = sel.closest(".dirEntry, .entry");
		const entPath = selEnt.dataset.entryPath;
		let ent = selEnt;
		let sub = "";
		const subEnt = sel.closest(".subEntry");
		if (subEnt) {
			ent = subEnt;
			sub = ent.dataset.sub;
		}
		let ctg = "property";
		let prop = LastPickedProperty[ent.dataset.entryType] || "";
		let withStatus = false;
		const info = sel.closest(".info");
		if (info) {
			ctg = infoCategory(info);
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
					dot.dataset.entryType = ent.dataset.entryType;
					dot.dataset.value = s;
					const val = document.createElement("div");
					val.classList.add("selectStatusMenuItemValue");
					let t = s;
					if (s == "") {
						t = "(none)";
					}
					val.textContent = t;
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
			let t = p || ">";
			const pastInfo = selEnt.classList.contains("dirEntry") && shownInfo(p)?.closest(".pastInfo");
			if (pastInfo) {
				t += `@${pastInfo.dataset.pastVersion}`;
			}
			opt.textContent = t;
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
		setTimeout(() => {
			pickerValue.focus();
		}, 0);
	}
	// slightly adjust the popup position to align statusDots.
	popup.style.removeProperty("right");
	const right = sel.closest(".right");
	const offset = offsetFrom(sel, right);
	const status = popup.querySelector(".selectStatusMenu");
	const picker = popup.querySelector(".propertyPicker");
	popup.style.left = `${String(offset.left)}px`;
	popup.style.top = `${String(offset.top + sel.offsetHeight)}px`;
	popup.insertBefore(status, picker); // default style
	popup.classList.add("expose");
	const value = popup.querySelector(".propertyPickerValue");
	value.style.width = value.dataset.oldWidth;
	// sometimes the popup is placed outside of the window. prevent it.
	const bodyRect = document.body.getBoundingClientRect();
	const popupRect = popup.getBoundingClientRect();
	const valueRect = value.getBoundingClientRect();
	const bodyWidth = bodyRect.width - 30; // for left, right margin
	if (popupRect.width > bodyWidth) {
		const over = Math.floor(popupRect.width - bodyWidth);
		value.style.width = `${String(valueRect.width - over)}px`;
	}
	if (popupRect.right > bodyRect.right - 15) { // for right margin
		popup.style.removeProperty("left");
		popup.style.right = "15px";
	}
}

// autoComplete takes an input tag and the labels and values to complete it with.
// It calls oncomplete with the value the user selected.
// It calls oncomplete with the raw input value when no item matches it.
// It returns a clean function that unbinds the autoComplete handlers of the input.
function autoComplete(input, labels, vals, oncomplete) {
	// Turn off browser's default autocomplete behavior.
	input.setAttribute("autocomplete", "off");
	let focus = -1;
	const oninput = () => {
		let search = input.value;
		if (input.contentEditable == "true") {
			search = input.textContent.trim();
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
		menu.style.left = `${String(menuAt.left)}px`;
		menu.style.top = `${String(menuAt.top)}px`;
		menu.replaceChildren();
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
			const strong = document.createElement("strong");
			strong.textContent = match;
			item.append(pre, strong, post);
			item.dataset.label = labels[i];
			item.dataset.value = vals[i];
			menu.appendChild(item);
		}
		if (menu.children.length != 0) {
			menu.classList.remove("invisible");
		}
	}
	// Don't set input.onkeydown, it will wipe out the default behavior (typing characters) of the input.
	const onkeydown = (event) => {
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
	const onkeyup = () => {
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
	// clean clears event handlers bound in this function.
	function clean() {
		input.removeEventListener("input", oninput);
		input.removeEventListener("keydown", onkeydown);
		input.removeEventListener("keyup", onkeyup);
	}
	return clean;
}

// cleanAutoComplete is a function that clears autoComplete handlers bound to .propertyPickerValue.
// It doesn't feel great, but I couldn't think of a better way to clear them for now.
let cleanAutoComplete = null;

function reloadPropertyPicker(popup, ctg, prop, forceProp) {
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
	const entPath = popup.dataset.entryPath;
	let path = entPath;
	if (popup.dataset.sub != "") {
		path += `/${popup.dataset.sub}`
	}
	const updateInputs = (type, value) => {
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
		postForge("/api/entry-environs", data, (envs, err) => {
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
		postForge("/api/entry-access-list", data, (accs, err) => {
			if (err) {
				printErrorStatus(err);
				return;
			}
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
		postForge("/api/entry-environs", data, (envs, err) => {
			if (err) {
				printErrorStatus(err);
				return;
			}
			const environs = [];
			for (const e of envs) {
				let l = `${e.Name}=${e.Value.replaceAll("\n", "\\\n")}`;
				if (e.Path != path) {
					l = `~${l}`;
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
		postForge("/api/entry-access-list", data, (accs, err) => {
			if (err) {
				printErrorStatus(err);
				return;
			}
			const accessList = [];
			for (const a of accs) {
				let l = `${a.Name}=${a.Value}`;
				if (a.Path != path) {
					l = `~${l}`;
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
		data.append("path", propertyPath(path, prop))
		data.append("name", prop)
		postForge("/api/get-property", data, (p, err) => {
			if (err) {
				printErrorStatus(err);
				return;
			}
			updateInputs(p.Type, p.Value);
			if (nameInput.dataset.type == "user") {
				cleanAutoComplete = autoComplete(valueInput, AllUserLabels, AllUserNames, (value) => {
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

// subEntryAdder returns the input box for adding sub entries.
// Only one is made and shared by all entries, as only one can be used at a time.
function subEntryAdder() {
	let adder = document.querySelector(".subEntryAdder");
	if (adder) {
		return adder;
	}
	const tmpl = document.createElement("template");
	tmpl.innerHTML = `<div class="subEntryAdder"><div class="subEntryAdderInput" contenteditable="true"></div><div>+</div></div>`;
	adder = tmpl.content.firstChild;
	const input = adder.querySelector(".subEntryAdderInput");
	input.onkeydown = (event) => {
		if (event.key == "Enter") {
			event.preventDefault();
			const thisEnt = event.target.closest(".entry");
			const sub = input.textContent;
			if (sub.includes(" ")) {
				printErrorStatus(`cannot create entry with name that has space: ${sub}`);
				return;
			}
			let selected = selectedEntries();
			if (selected.length == 0) {
				selected = [thisEnt];
			}
			const paths = [];
			const types = [];
			for (const sel of selected) {
				if (sel.querySelector(`.subEntry[data-sub="${sub}"]`)) {
					// The parent already has the entry we want to create.
					continue;
				}
				let parent = sel.dataset.entryPath;
				if (parent == "/") {
					parent = "";
				}
				paths.push(`${parent}/${sub}`);
				// BUG: 'fx/a' should follow possibleSubTypes of 'fx', not of the selected entry.
				// find the real types for nested sub entries
				types.push(sel.dataset.possibleSubTypes);
			}
			if (paths.length == 0) {
				printStatus(`nothing to do; all the entries already have '${sub}' entry`);
				return;
			}
			const data = new FormData();
			for (const i in paths) {
				data.append("path", paths[i]);
				data.append("type", types[i]);
			}
			postForge("/api/add-entry", data, (_, err) => {
				if (err) {
					printErrorStatus(`cannot add entry: ${err}`);
					return;
				}
				const d = new FormData();
				for (const path of paths) {
					d.append("path", path);
				}
				postForge("/api/get-entries", d, (ents, err) => {
					if (err) {
						printErrorStatus(`cannot get entry: ${err}`);
						return;
					}
					for (const ent of ents) {
						const path = ent.Path;
						if (!path.endsWith(sub)) {
							console.log(`wanted to create sub entry${sub} but actaully created:${path}`);
							return;
						}
						let parent = path.slice(0, path.length - sub.length - 1);
						if (parent == "") {
							parent = "/";
						}
						const prop = ent.Property;
						const tmpl = document.createElement("template");
						tmpl.innerHTML = `<div class="subEntry"></div>`;
						const subEntry = tmpl.content.firstChild;
						subEntry.textContent = sub;
						subEntry.dataset.sub = sub;
						subEntry.dataset.entryType = ent.Type;
						subEntry.dataset.value = "";
						if (prop.status) {
							subEntry.dataset.value = prop.status.Value;
						}
						// temporary border to let the user notice new subEntry entries. (until the page reloads)
						subEntry.classList.add("newSubEntry");
						const subEnt = document.querySelector(`.entry[data-entry-path="${parent}"]`);
						if (!subEnt) {
							// this could happen when the user created a non-direct child. eg. fx/main
							// TODO: handle this gracefully
							continue;
						}
						const subEnts = subEnt.querySelector(`.subEntries`);
						subEnts.append(subEntry);
						// TODO: hover on the new subEntry entries doesn't work
					}
					const subArea = thisEnt.querySelector(".subEntryArea");
					subArea.classList.remove("adding");
					const adderInput = thisEnt.querySelector(".subEntryAdderInput");
					if (adderInput != null) {
						// The input stays with this entry unless another entry took it meanwhile.
						adderInput.innerHTML = "";
					}
					printStatus("done");
				});

			});
		}
	}
	return adder;
}

function cancelSubEntryAdding() {
	const subEntryAdding = document.querySelector(".subEntryArea.adding");
	if (subEntryAdding == null) {
		return false;
	}
	const editable = subEntryAdding.querySelector(".subEntryAdderInput");
	editable.textContent = "";
	subEntryAdding.classList.remove("adding");
	return true;
}

function stepOutEditMode(blurActive) {
	const subEntArea = document.querySelector(".entryArea");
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
				edit.textContent = edit.dataset.oldValue;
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
	return Array.from(document.querySelectorAll(".entry.selected"));
}
