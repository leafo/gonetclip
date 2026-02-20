(() => {
  const entriesEl = document.getElementById("entries");
  const stateEl = document.getElementById("connection-state");
  const textInput = document.getElementById("text-input");
  const shareTextBtn = document.getElementById("share-text");
  const pasteZone = document.getElementById("paste-zone");

  const entries = [];
  const byID = new Map();
  let socket;
  let reconnectDelayMs = 800;

  function updateConnectionState(text) {
    stateEl.textContent = text;
  }

  function formatTime(value) {
    try {
      return new Date(value).toLocaleString();
    } catch (_err) {
      return value;
    }
  }

  function addEntry(entry) {
    if (!entry || !entry.id || byID.has(entry.id)) {
      return false;
    }

    byID.set(entry.id, entry);
    entries.push(entry);
    entries.sort((a, b) => new Date(b.created_at) - new Date(a.created_at));
    return true;
  }

  function addEntries(items) {
    let changed = false;
    for (const entry of items || []) {
      if (addEntry(entry)) {
        changed = true;
      }
    }
    if (changed) {
      renderEntries();
    }
  }

  function renderEntries() {
    entriesEl.innerHTML = "";

    if (entries.length === 0) {
      const empty = document.createElement("p");
      empty.className = "empty";
      empty.textContent = "No clipboard entries yet.";
      entriesEl.appendChild(empty);
      return;
    }

    for (const entry of entries) {
      const wrapper = document.createElement("article");
      wrapper.className = "entry";

      const meta = document.createElement("div");
      meta.className = "entry-meta";
      meta.textContent = formatTime(entry.created_at);
      wrapper.appendChild(meta);

      if (entry.text) {
        const text = document.createElement("p");
        text.className = "entry-text";
        text.textContent = entry.text;
        wrapper.appendChild(text);
      }

      if (entry.image_base64 && entry.image_mime) {
        const img = document.createElement("img");
        img.className = "entry-image";
        img.loading = "lazy";
        img.alt = "Pasted image";
        img.src = `data:${entry.image_mime};base64,${entry.image_base64}`;
        wrapper.appendChild(img);
      }

      entriesEl.appendChild(wrapper);
    }
  }

  async function fetchSnapshot() {
    const response = await fetch("/api/entries", {
      headers: { Accept: "application/json" },
    });
    if (!response.ok) {
      throw new Error(`failed to fetch entries: ${response.status}`);
    }
    const data = await response.json();
    addEntries(data);
  }

  function openSocket() {
    const protocol = location.protocol === "https:" ? "wss" : "ws";
    socket = new WebSocket(`${protocol}://${location.host}/ws`);

    socket.addEventListener("open", () => {
      reconnectDelayMs = 800;
      updateConnectionState("Live updates connected");
    });

    socket.addEventListener("message", (evt) => {
      let msg;
      try {
        msg = JSON.parse(evt.data);
      } catch (_err) {
        return;
      }

      if (msg.type === "snapshot") {
        addEntries(msg.entries || []);
        return;
      }

      if (msg.type === "entry_created" && msg.entry) {
        if (addEntry(msg.entry)) {
          renderEntries();
        }
      }
    });

    socket.addEventListener("close", () => {
      updateConnectionState("Disconnected, reconnecting...");
      setTimeout(openSocket, reconnectDelayMs);
      reconnectDelayMs = Math.min(reconnectDelayMs * 1.7, 10000);
    });

    socket.addEventListener("error", () => {
      socket.close();
    });
  }

  function dataURLToBase64(dataURL) {
    const marker = ";base64,";
    const idx = dataURL.indexOf(marker);
    if (idx === -1) {
      return dataURL;
    }
    return dataURL.slice(idx + marker.length);
  }

  function fileToDataURL(file) {
    return new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve(String(reader.result || ""));
      reader.onerror = () => reject(new Error("failed to read clipboard image"));
      reader.readAsDataURL(file);
    });
  }

  async function payloadFromClipboardEvent(event) {
    const data = event.clipboardData;
    if (!data) {
      return { text: "", image: null };
    }

    const text = data.getData("text/plain") || "";
    let image = null;

    for (const item of data.items || []) {
      if (item.kind === "file" && item.type.startsWith("image/")) {
        const file = item.getAsFile();
        if (!file) {
          continue;
        }

        const dataURL = await fileToDataURL(file);
        image = {
          mime: file.type,
          data_base64: dataURLToBase64(dataURL),
        };
        break;
      }
    }

    return { text, image };
  }

  async function submitPayload(payload) {
    if (!payload.text && !payload.image) {
      return;
    }

    const response = await fetch("/api/entries", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    });

    if (!response.ok) {
      const message = await response.text();
      throw new Error(message || `submit failed: ${response.status}`);
    }

    const created = await response.json();
    if (addEntry(created)) {
      renderEntries();
    }
  }

  async function handlePaste(event) {
    event.preventDefault();

    try {
      const payload = await payloadFromClipboardEvent(event);
      await submitPayload(payload);
      textInput.value = "";
    } catch (err) {
      updateConnectionState(`Paste failed: ${err.message}`);
      setTimeout(() => updateConnectionState("Live updates connected"), 2500);
    }
  }

  shareTextBtn.addEventListener("click", async () => {
    const text = textInput.value;
    if (!text) {
      return;
    }

    try {
      await submitPayload({ text });
      textInput.value = "";
    } catch (err) {
      updateConnectionState(`Submit failed: ${err.message}`);
    }
  });

  pasteZone.addEventListener("paste", handlePaste);
  pasteZone.addEventListener("dragover", (event) => {
    event.preventDefault();
  });
  pasteZone.addEventListener("drop", async (event) => {
    event.preventDefault();

    const files = Array.from(event.dataTransfer?.files || []);
    const imageFile = files.find((file) => file.type.startsWith("image/"));
    if (!imageFile) {
      return;
    }

    try {
      const dataURL = await fileToDataURL(imageFile);
      await submitPayload({
        image: {
          mime: imageFile.type,
          data_base64: dataURLToBase64(dataURL),
        },
      });
    } catch (err) {
      updateConnectionState(`Drop failed: ${err.message}`);
    }
  });

  document.addEventListener("paste", (event) => {
    const target = event.target;
    if (target === textInput || target === pasteZone) {
      return;
    }
    handlePaste(event);
  });

  (async () => {
    renderEntries();
    await fetchSnapshot();
    openSocket();
    updateConnectionState("Live updates connected");
  })().catch((err) => {
    updateConnectionState(`Startup failed: ${err.message}`);
    openSocket();
  });
})();
