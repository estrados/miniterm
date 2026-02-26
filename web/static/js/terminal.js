(function () {
  "use strict";

  var sessions = {};
  var activeId = null;
  var nextId = 1;

  var terminalArea = document.getElementById("terminal-area");
  var sessionList = document.getElementById("session-list");
  var modal = document.getElementById("new-session-modal");
  var modeSelect = document.getElementById("session-mode");
  var sshFields = document.getElementById("ssh-fields");
  var sidebar = document.getElementById("sidebar");
  var hamburger = document.getElementById("hamburger");
  var sidebarOverlay = document.getElementById("sidebar-overlay");

  var termOpts = {
    cursorBlink: true,
    fontSize: 14,
    fontFamily: "'JetBrains Mono', 'Fira Code', 'Cascadia Code', Menlo, monospace",
    theme: {
      background: "#1a1b26",
      foreground: "#c0caf5",
      cursor: "#c0caf5",
    },
  };

  // ── Modal ──

  modeSelect.addEventListener("change", function () {
    sshFields.style.display = modeSelect.value === "ssh" ? "" : "none";
  });

  document.getElementById("btn-new-session").addEventListener("click", function () {
    modeSelect.value = "local";
    sshFields.style.display = "none";
    document.getElementById("ssh-user").value = "";
    document.getElementById("ssh-host").value = "";
    modal.classList.add("open");
  });

  document.getElementById("modal-cancel").addEventListener("click", function () {
    modal.classList.remove("open");
  });

  document.getElementById("modal-connect").addEventListener("click", function () {
    var mode = modeSelect.value;
    var opts = { mode: mode };
    if (mode === "ssh") {
      opts.sshUser = document.getElementById("ssh-user").value;
      opts.sshHost = document.getElementById("ssh-host").value;
      if (!opts.sshHost) {
        document.getElementById("ssh-host").focus();
        return;
      }
    }
    modal.classList.remove("open");
    createSession(opts);
  });

  // Close modal on backdrop click
  modal.addEventListener("click", function (e) {
    if (e.target === modal) modal.classList.remove("open");
  });

  // ── Hamburger / mobile sidebar ──

  hamburger.addEventListener("click", function () {
    sidebar.classList.toggle("open");
    sidebarOverlay.classList.toggle("open");
  });

  sidebarOverlay.addEventListener("click", function () {
    sidebar.classList.remove("open");
    sidebarOverlay.classList.remove("open");
  });

  function closeMobileSidebar() {
    sidebar.classList.remove("open");
    sidebarOverlay.classList.remove("open");
  }

  // ── Session management ──

  function buildLabel(opts) {
    if (opts.mode === "ssh") {
      var user = opts.sshUser || "ssh";
      return user + "@" + opts.sshHost;
    }
    return "local";
  }

  function createSession(opts) {
    var id = "s" + nextId++;
    var label = buildLabel(opts);

    // Terminal container
    var container = document.createElement("div");
    container.className = "terminal-container";
    container.id = "tc-" + id;
    terminalArea.appendChild(container);

    // Terminal instance
    var term = new Terminal(termOpts);
    var fitAddon = new FitAddon.FitAddon();
    term.loadAddon(fitAddon);
    term.open(container);

    // WebSocket
    var proto = location.protocol === "https:" ? "wss:" : "ws:";
    var ws = new WebSocket(proto + "//" + location.host + "/ws");
    ws.binaryType = "arraybuffer";

    var session = {
      id: id,
      term: term,
      fitAddon: fitAddon,
      ws: ws,
      mode: opts.mode,
      label: label,
      containerEl: container,
    };
    sessions[id] = session;

    ws.onopen = function () {
      var connectMsg = {
        type: "connect",
        cols: term.cols,
        rows: term.rows,
        mode: opts.mode || "local",
      };
      if (opts.sshUser) connectMsg.sshUser = opts.sshUser;
      if (opts.sshHost) connectMsg.sshHost = opts.sshHost;
      ws.send(JSON.stringify(connectMsg));
    };

    ws.onmessage = function (ev) {
      if (ev.data instanceof ArrayBuffer) {
        term.write(new Uint8Array(ev.data));
      } else {
        // Could be status message or text
        try {
          var msg = JSON.parse(ev.data);
          if (msg.type === "error") {
            term.write("\r\n\x1b[31m[error: " + msg.message + "]\x1b[0m\r\n");
          }
          // "connected" → no visual feedback needed
        } catch (e) {
          term.write(ev.data);
        }
      }
    };

    ws.onclose = function () {
      term.write("\r\n\x1b[31m[connection closed]\x1b[0m\r\n");
    };

    term.onData(function (data) {
      if (ws.readyState === WebSocket.OPEN) {
        ws.send(new TextEncoder().encode(data));
      }
    });

    term.onResize(function (size) {
      if (ws.readyState === WebSocket.OPEN) {
        ws.send(JSON.stringify({
          type: "resize",
          cols: size.cols,
          rows: size.rows,
        }));
      }
    });

    // Sidebar entry
    addSidebarEntry(id, label);

    // Switch to this session
    switchSession(id);
    closeMobileSidebar();
  }

  function addSidebarEntry(id, label) {
    var li = document.createElement("li");
    li.dataset.id = id;

    var span = document.createElement("span");
    span.className = "session-label";
    span.textContent = label;
    li.appendChild(span);

    var closeBtn = document.createElement("button");
    closeBtn.className = "session-close";
    closeBtn.innerHTML = "&times;";
    closeBtn.title = "Close session";
    closeBtn.addEventListener("click", function (e) {
      e.stopPropagation();
      closeSession(id);
    });
    li.appendChild(closeBtn);

    li.addEventListener("click", function () {
      switchSession(id);
      closeMobileSidebar();
    });

    sessionList.appendChild(li);
  }

  function switchSession(id) {
    if (!sessions[id]) return;
    activeId = id;

    // Hide all containers, show selected
    var containers = terminalArea.querySelectorAll(".terminal-container");
    for (var i = 0; i < containers.length; i++) {
      containers[i].classList.remove("active");
    }
    sessions[id].containerEl.classList.add("active");

    // Update sidebar active state
    var items = sessionList.querySelectorAll("li");
    for (var j = 0; j < items.length; j++) {
      items[j].classList.remove("active");
      if (items[j].dataset.id === id) {
        items[j].classList.add("active");
      }
    }

    // Fit and focus
    sessions[id].fitAddon.fit();
    sessions[id].term.focus();
  }

  function closeSession(id) {
    var session = sessions[id];
    if (!session) return;

    // Close WebSocket
    if (session.ws.readyState === WebSocket.OPEN) {
      session.ws.close();
    }

    // Dispose terminal
    session.term.dispose();

    // Remove DOM
    session.containerEl.remove();
    var li = sessionList.querySelector("li[data-id='" + id + "']");
    if (li) li.remove();

    delete sessions[id];

    // Switch to another session if we closed the active one
    if (activeId === id) {
      var remaining = Object.keys(sessions);
      if (remaining.length > 0) {
        switchSession(remaining[0]);
      } else {
        activeId = null;
      }
    }
  }

  // ── Window resize ──

  window.addEventListener("resize", function () {
    if (activeId && sessions[activeId]) {
      sessions[activeId].fitAddon.fit();
    }
  });

  // ── Auto-create first local session ──

  createSession({ mode: "local" });
})();
