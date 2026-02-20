(() => {
  const entriesEl = document.getElementById("entries");
  const stateEl = document.getElementById("connection-state");
  const stateTextEl = document.getElementById("connection-state-text");
  const textInput = document.getElementById("text-input");
  const shareTextBtn = document.getElementById("share-text");

  const entries = [];
  const byID = new Map();
  let socket;
  let reconnectDelayMs = 800;

  function setConnectionState(state) {
    const labels = {
      connecting: "Connecting",
      connected: "Connected",
      reconnecting: "Reconnecting",
      disconnected: "Disconnected",
    };
    stateEl.dataset.state = state;
    stateTextEl.textContent = labels[state] || "Disconnected";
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

      if (entry.file_download_url && entry.file_name && !entry.image_base64) {
        const link = document.createElement("a");
        link.className = "entry-file-link";
        link.href = entry.file_download_url;
        link.download = entry.file_name;
        const size = Number.isFinite(entry.file_size) ? ` (${entry.file_size} bytes)` : "";
        link.textContent = `Download ${entry.file_name}${size}`;
        wrapper.appendChild(link);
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
    setConnectionState("connecting");
    socket = new WebSocket(`${protocol}://${location.host}/ws`);

    socket.addEventListener("open", () => {
      reconnectDelayMs = 800;
      setConnectionState("connected");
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
      setConnectionState("reconnecting");
      setTimeout(openSocket, reconnectDelayMs);
      reconnectDelayMs = Math.min(reconnectDelayMs * 1.7, 10000);
    });

    socket.addEventListener("error", () => {
      setConnectionState("disconnected");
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
      reader.onerror = () => reject(new Error("failed to read clipboard file"));
      reader.readAsDataURL(file);
    });
  }

  function fileFromClipboard(data) {
    for (const item of data?.items || []) {
      if (item.kind === "file") {
        return item.getAsFile();
      }
    }
    return null;
  }

  function snapshotClipboardData(data) {
    const types = Array.from(data?.types || []);
    const items = Array.from(data?.items || []).map((item) => {
      const snapshot = {
        kind: item.kind,
        type: item.type,
      };

      if (item.kind === "file") {
        const file = item.getAsFile();
        if (file) {
          snapshot.file = {
            name: file.name,
            size: file.size,
            type: file.type,
            lastModified: file.lastModified,
          };
        }
      }

      return snapshot;
    });

    const dataByType = {};
    for (const type of types) {
      try {
        dataByType[type] = data.getData(type);
      } catch (_err) {
        dataByType[type] = null;
      }
    }

    return { types, items, dataByType };
  }

  async function payloadFromClipboardData(data) {
    const text = data.getData("text/plain") || "";
    const file = fileFromClipboard(data);
    let payloadFile = null;

    if (file) {
      const dataURL = await fileToDataURL(file);
      payloadFile = {
        name: file.name || "",
        mime: file.type || "application/octet-stream",
        data_base64: dataURLToBase64(dataURL),
      };
    }

    return { text, file: payloadFile };
  }

  async function submitPayload(payload) {
    if (!payload.text && !payload.file) {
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

  shareTextBtn.addEventListener("click", async () => {
    const text = textInput.value;
    if (!text) {
      return;
    }

    try {
      await submitPayload({ text });
      textInput.value = "";
    } catch (err) {
      console.error("Submit failed:", err);
    }
  });

  document.addEventListener("paste", async (event) => {
    const data = event.clipboardData;
    if (!data) {
      console.log("[gonetclip] global paste clipboardData snapshot", null);
      return;
    }
    console.log(
      "[gonetclip] global paste clipboardData snapshot",
      snapshotClipboardData(data),
    );

    const hasFile = fileFromClipboard(data) !== null;
    if (event.target === textInput && !hasFile) {
      return;
    }

    event.preventDefault();
    try {
      const payload = await payloadFromClipboardData(data);
      await submitPayload(payload);
    } catch (err) {
      console.error("Paste failed:", err);
    }
  });
  document.addEventListener("dragover", (event) => {
    event.preventDefault();
  });
  document.addEventListener("drop", async (event) => {
    event.preventDefault();

    const files = Array.from(event.dataTransfer?.files || []);
    const droppedFile = files[0];
    if (!droppedFile) {
      return;
    }

    try {
      const dataURL = await fileToDataURL(droppedFile);
      await submitPayload({
        file: {
          name: droppedFile.name || "",
          mime: droppedFile.type || "application/octet-stream",
          data_base64: dataURLToBase64(dataURL),
        },
      });
    } catch (err) {
      console.error("Drop failed:", err);
    }
  });

  (async () => {
    renderEntries();
    await fetchSnapshot();
    openSocket();
  })().catch((err) => {
    console.error("Startup failed:", err);
    setConnectionState("disconnected");
    openSocket();
  });
})();
