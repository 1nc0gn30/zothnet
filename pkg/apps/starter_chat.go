package apps

// starterAppZothChat defines the ZothChat Sovereign E2EE Messenger starter app.
const starterAppZothChat = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>ZothChat • Sovereign E2EE Messenger</title>
  <style>
    :root {
      --bg: #FAF8F3;
      --surface: #FFFFFF;
      --surface-sidebar: #FAF8F3;
      --surface-card: #FFFFFF;
      --surface-bubble-me: #FAF8F3;
      --surface-bubble-peer: #FFFFFF;
      --border: #1E1B18;
      --border-bright: #3D3730;
      --border-focus: #B8860B;
      --neon-cyan: #B8860B;
      --neon-emerald: #B8860B;
      --neon-amber: #B8860B;
      --neon-red: #C0392B;
      --neon-purple: #9A6F0B;
      --text-main: #111111;
      --text-muted: #555047;
      --text-dim: #7A7265;
      --font-mono: 'JetBrains Mono', ui-monospace, monospace;
      --font-sans: 'Space Grotesk', 'Syne', system-ui, -apple-system, sans-serif;
    }

    * { box-sizing: border-box; margin: 0; padding: 0; }

    body {
      background: var(--bg);
      background-image: radial-gradient(rgba(184, 134, 11, 0.08) 1px, transparent 1px);
      background-size: 12px 12px;
      color: var(--text-main);
      font-family: var(--font-sans);
      font-size: 13px;
      line-height: 1.5;
      height: 100vh;
      display: flex;
      flex-direction: column;
      overflow: hidden;
      padding: 0.75rem;
    }

    /* Top Global Header */
    header.app-header {
      display: flex;
      justify-content: space-between;
      align-items: center;
      padding: 0.65rem 1rem;
      background: var(--surface);
      border: 1.5px solid var(--border);
      border-radius: 8px;
      margin-bottom: 0.65rem;
      flex-shrink: 0;
      gap: 0.75rem;
      box-shadow: 2px 2px 0 var(--border);
    }

    .brand-wrap {
      display: flex;
      align-items: center;
      gap: 0.65rem;
    }

    .brand-icon {
      font-size: 1.35rem;
      color: var(--neon-cyan);
    }

    .brand-titles h1 {
      font-size: 1.05rem;
      font-weight: 800;
      letter-spacing: 0.04em;
      text-transform: uppercase;
      color: var(--text-main);
      display: flex;
      align-items: center;
      gap: 0.5rem;
    }

    .tag-e2ee {
      font-family: var(--font-mono);
      font-size: 9px;
      padding: 0.15rem 0.45rem;
      border-radius: 4px;
      background: rgba(184, 134, 11, 0.1);
      border: 1.5px solid var(--border);
      color: var(--neon-cyan);
      font-weight: 800;
      letter-spacing: 0.05em;
    }

    .brand-subtitle {
      font-size: 10.5px;
      color: var(--text-muted);
      font-family: var(--font-mono);
    }

    .header-center {
      display: flex;
      align-items: center;
      gap: 0.5rem;
      font-family: var(--font-mono);
      font-size: 11px;
    }

    .device-badge {
      display: inline-flex;
      align-items: center;
      gap: 0.4rem;
      padding: 0.25rem 0.65rem;
      border-radius: 6px;
      background: #FAF8F3;
      border: 1.5px solid var(--border);
      color: var(--text-main);
      font-weight: 700;
      box-shadow: 1.5px 1.5px 0 var(--border);
    }

    .pulse-dot {
      width: 7px;
      height: 7px;
      border-radius: 50%;
      background: var(--neon-cyan);
      box-shadow: 0 0 6px var(--neon-cyan);
      animation: pulseAnim 2s infinite ease-in-out;
    }

    @keyframes pulseAnim {
      0%, 100% { opacity: 1; transform: scale(1); }
      50% { opacity: 0.4; transform: scale(0.85); }
    }

    .header-actions {
      display: flex;
      align-items: center;
      gap: 0.5rem;
    }

    .btn-coffee {
      display: inline-flex;
      align-items: center;
      gap: 0.35rem;
      background: #FFFFFF;
      border: 1.5px solid var(--border);
      color: var(--text-main);
      text-decoration: none;
      padding: 0.3rem 0.65rem;
      border-radius: 6px;
      font-size: 11px;
      font-weight: 700;
      font-family: var(--font-mono);
      transition: all 0.15s ease;
      box-shadow: 1.5px 1.5px 0 var(--border);
    }

    .btn-coffee:hover {
      background: var(--neon-cyan);
      color: #FFFFFF;
    }

    /* Main Bento Chat Layout */
    .bento-chat-layout {
      display: flex;
      flex: 1;
      border: 1.5px solid var(--border);
      border-radius: 8px;
      overflow: hidden;
      background: var(--surface);
      box-shadow: 3px 3px 0 var(--border);
      min-height: 0;
    }

    /* Left Sidebar */
    .sidebar {
      width: 280px;
      flex-shrink: 0;
      background: var(--surface-sidebar);
      border-right: 1.5px solid var(--border);
      display: flex;
      flex-direction: column;
      overflow: hidden;
    }

    .sidebar-controls {
      padding: 0.75rem;
      border-bottom: 1.5px solid var(--border);
      display: flex;
      flex-direction: column;
      gap: 0.5rem;
    }

    .search-input-wrap {
      position: relative;
    }

    .search-input-wrap input {
      width: 100%;
      background: #FFFFFF;
      border: 1.5px solid var(--border);
      color: var(--text-main);
      border-radius: 6px;
      padding: 0.45rem 0.6rem 0.45rem 1.8rem;
      font-size: 11.5px;
      font-family: var(--font-mono);
      outline: none;
      transition: border-color 0.15s;
      box-shadow: inset 1px 1px 2px rgba(30,27,24,0.04);
    }

    .search-input-wrap input:focus {
      border-color: var(--border-focus);
    }

    .search-icon {
      position: absolute;
      left: 0.55rem;
      top: 50%;
      transform: translateY(-50%);
      color: var(--text-dim);
      font-size: 11px;
      pointer-events: none;
    }

    .btn-new-chat {
      background: #B8860B;
      border: 1.5px solid var(--border);
      color: #FFFFFF;
      font-weight: 800;
      font-size: 11px;
      font-family: var(--font-mono);
      padding: 0.45rem 0.65rem;
      border-radius: 6px;
      cursor: pointer;
      display: flex;
      align-items: center;
      justify-content: center;
      gap: 0.4rem;
      transition: all 0.15s;
      box-shadow: 1.5px 1.5px 0 var(--border);
    }

    .btn-new-chat:hover {
      background: #9A6F0B;
    }

    .sidebar-list {
      flex: 1;
      overflow-y: auto;
      padding: 0.5rem 0.4rem;
      display: flex;
      flex-direction: column;
      gap: 0.65rem;
    }

    .sidebar-section-title {
      font-size: 9.5px;
      font-weight: 800;
      font-family: var(--font-mono);
      text-transform: uppercase;
      letter-spacing: 0.08em;
      color: var(--text-dim);
      padding: 0 0.5rem;
      margin-bottom: 0.2rem;
      display: flex;
      justify-content: space-between;
    }

    .conv-item {
      display: flex;
      align-items: center;
      gap: 0.6rem;
      padding: 0.5rem 0.6rem;
      border-radius: 6px;
      cursor: pointer;
      border: 1.5px solid transparent;
      background: transparent;
      transition: all 0.12s ease;
      position: relative;
    }

    .conv-item:hover {
      background: #FFFFFF;
      border-color: var(--border);
    }

    .conv-item.active {
      background: #FFFFFF;
      border-color: var(--border);
      box-shadow: 1.5px 1.5px 0 var(--border);
    }

    .conv-avatar {
      width: 28px;
      height: 28px;
      border-radius: 6px;
      background: #FFFFFF;
      border: 1.5px solid var(--border);
      display: flex;
      align-items: center;
      justify-content: center;
      font-family: var(--font-mono);
      font-size: 11px;
      font-weight: 800;
      color: var(--neon-cyan);
      flex-shrink: 0;
    }

    .conv-avatar.channel {
      color: #111111;
      border-color: var(--border);
    }

    .conv-details {
      flex: 1;
      min-width: 0;
    }

    .conv-row-top {
      display: flex;
      justify-content: space-between;
      align-items: baseline;
      gap: 0.25rem;
    }

    .conv-name {
      font-size: 12px;
      font-weight: 700;
      color: var(--text-main);
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }

    .conv-time {
      font-size: 9.5px;
      font-family: var(--font-mono);
      color: var(--text-dim);
    }

    .conv-row-bottom {
      display: flex;
      justify-content: space-between;
      align-items: center;
      gap: 0.25rem;
      margin-top: 0.15rem;
    }

    .conv-last-msg {
      font-size: 10.5px;
      color: var(--text-muted);
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
      flex: 1;
      font-family: var(--font-mono);
    }

    .unread-pill {
      background: var(--neon-cyan);
      color: #FFFFFF;
      font-size: 9px;
      font-family: var(--font-mono);
      font-weight: 800;
      border-radius: 10px;
      padding: 0.05rem 0.35rem;
      line-height: 1.2;
    }

    .contact-status-dot {
      width: 6px;
      height: 6px;
      border-radius: 50%;
      background: var(--neon-cyan);
      box-shadow: 0 0 6px var(--neon-cyan);
      display: inline-block;
    }

    .contact-status-dot.idle {
      background: var(--text-dim);
      box-shadow: none;
    }

    .sidebar-footer {
      padding: 0.65rem 0.75rem;
      border-top: 1.5px solid var(--border);
      background: #FAF8F3;
      display: flex;
      justify-content: space-between;
      align-items: center;
      gap: 0.5rem;
    }

    .btn-panic {
      width: 100%;
      background: #FFFFFF;
      border: 1.5px solid var(--neon-red);
      color: var(--neon-red);
      font-family: var(--font-mono);
      font-size: 11px;
      font-weight: 800;
      padding: 0.45rem;
      border-radius: 6px;
      cursor: pointer;
      display: flex;
      align-items: center;
      justify-content: center;
      gap: 0.35rem;
      transition: all 0.15s;
      box-shadow: 1.5px 1.5px 0 var(--neon-red);
    }

    .btn-panic:hover {
      background: var(--neon-red);
      color: #FFFFFF;
    }

    /* Right Main Chat Pane */
    .main-chat-pane {
      flex: 1;
      display: flex;
      flex-direction: column;
      background: var(--bg);
      background-image: radial-gradient(rgba(184, 134, 11, 0.08) 1px, transparent 1px);
      background-size: 12px 12px;
      min-width: 0;
    }

    .chat-header {
      padding: 0.65rem 1rem;
      background: var(--surface);
      border-bottom: 1.5px solid var(--border);
      display: flex;
      justify-content: space-between;
      align-items: center;
      gap: 0.75rem;
      flex-shrink: 0;
    }

    .active-recipient-info {
      display: flex;
      align-items: center;
      gap: 0.65rem;
      min-width: 0;
    }

    .active-avatar {
      width: 34px;
      height: 34px;
      border-radius: 8px;
      background: #FFFFFF;
      border: 1.5px solid var(--border);
      display: flex;
      align-items: center;
      justify-content: center;
      font-family: var(--font-mono);
      font-size: 14px;
      font-weight: 800;
      color: var(--neon-cyan);
      flex-shrink: 0;
      box-shadow: 1.5px 1.5px 0 var(--border);
    }

    .active-titles {
      min-width: 0;
    }

    .active-title-row {
      display: flex;
      align-items: center;
      gap: 0.45rem;
    }

    .active-name {
      font-size: 13.5px;
      font-weight: 800;
      color: var(--text-main);
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }

    .active-short-id {
      font-family: var(--font-mono);
      font-size: 10px;
      color: var(--neon-cyan);
      background: #FAF8F3;
      padding: 0.15rem 0.45rem;
      border-radius: 4px;
      border: 1.5px solid var(--border);
      font-weight: 700;
    }

    .active-subtext {
      font-size: 10px;
      font-family: var(--font-mono);
      color: var(--text-muted);
    }

    .chat-header-actions {
      display: flex;
      align-items: center;
      gap: 0.5rem;
      flex-shrink: 0;
    }

    .sphinx-status-pill {
      display: inline-flex;
      align-items: center;
      gap: 0.35rem;
      background: #FAF8F3;
      border: 1.5px solid var(--border);
      padding: 0.25rem 0.6rem;
      border-radius: 6px;
      font-family: var(--font-mono);
      font-size: 10.5px;
      color: var(--neon-cyan);
      font-weight: 800;
      box-shadow: 1.5px 1.5px 0 var(--border);
    }

    .burn-control-wrap {
      display: flex;
      align-items: center;
      gap: 0.3rem;
      background: #FFFFFF;
      border: 1.5px solid var(--border);
      border-radius: 6px;
      padding: 0.2rem 0.45rem;
      box-shadow: 1.5px 1.5px 0 var(--border);
    }

    .burn-control-wrap label {
      font-size: 11px;
      color: var(--neon-cyan);
    }

    .burn-control-wrap select {
      background: transparent;
      border: none;
      color: var(--text-main);
      font-family: var(--font-mono);
      font-size: 11px;
      outline: none;
      cursor: pointer;
    }

    .burn-control-wrap select option {
      background: #FFFFFF;
      color: var(--text-main);
    }

    .btn-header-action {
      background: #FFFFFF;
      border: 1.5px solid var(--border);
      color: var(--text-main);
      font-family: var(--font-mono);
      font-size: 11px;
      font-weight: 700;
      padding: 0.28rem 0.55rem;
      border-radius: 6px;
      cursor: pointer;
      display: inline-flex;
      align-items: center;
      gap: 0.3rem;
      transition: all 0.12s;
      box-shadow: 1.5px 1.5px 0 var(--border);
    }

    .btn-header-action:hover {
      background: #FAF8F3;
      color: var(--neon-cyan);
    }

    /* Message Transcript Scroll Container */
    .transcript-container {
      flex: 1;
      overflow-y: auto;
      padding: 1rem;
      display: flex;
      flex-direction: column;
      gap: 0.65rem;
      min-height: 0;
    }

    .transcript-empty {
      margin: auto;
      text-align: center;
      max-width: 420px;
      padding: 2rem 1.5rem;
      background: #FFFFFF;
      border: 1.5px dashed var(--border);
      border-radius: 8px;
      box-shadow: 2px 2px 0 var(--border);
    }

    .transcript-empty .empty-icon {
      font-size: 2.2rem;
      margin-bottom: 0.6rem;
      color: var(--neon-cyan);
    }

    .transcript-empty h3 {
      font-size: 13.5px;
      font-weight: 700;
      margin-bottom: 0.4rem;
      color: var(--text-main);
    }

    .transcript-empty p {
      font-size: 11.5px;
      color: var(--text-muted);
      font-family: var(--font-mono);
      line-height: 1.5;
    }

    .message-card {
      max-width: 78%;
      padding: 0.65rem 0.85rem;
      border-radius: 8px;
      font-size: 12.5px;
      display: flex;
      flex-direction: column;
      gap: 0.25rem;
      animation: msgAppear 0.15s ease-out;
      position: relative;
    }

    @keyframes msgAppear {
      from { opacity: 0; transform: translateY(4px); }
      to { opacity: 1; transform: translateY(0); }
    }

    .message-card.outgoing {
      align-self: flex-end;
      background: #FFFFFF;
      border: 1.5px solid var(--neon-cyan);
      box-shadow: 2px 2px 0 var(--neon-cyan);
      border-bottom-right-radius: 2px;
    }

    .message-card.incoming {
      align-self: flex-start;
      background: #FFFFFF;
      border: 1.5px solid var(--border);
      box-shadow: 2px 2px 0 var(--border);
      border-bottom-left-radius: 2px;
    }

    .msg-header-row {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 0.75rem;
      font-family: var(--font-mono);
      font-size: 10px;
    }

    .msg-sender {
      font-weight: 700;
      color: var(--neon-cyan);
      display: flex;
      align-items: center;
      gap: 0.3rem;
    }

    .message-card.outgoing .msg-sender {
      color: var(--neon-emerald);
    }

    .msg-meta-right {
      display: flex;
      align-items: center;
      gap: 0.4rem;
      color: var(--text-dim);
    }

    .msg-burn-badge {
      display: inline-flex;
      align-items: center;
      gap: 0.2rem;
      background: rgba(255, 71, 87, 0.15);
      border: 1px solid var(--neon-red);
      color: var(--neon-red);
      padding: 0.05rem 0.35rem;
      border-radius: 4px;
      font-size: 9.5px;
      font-weight: 800;
      letter-spacing: 0.03em;
    }

    .msg-body {
      color: var(--text-main);
      font-family: var(--font-mono);
      white-space: pre-wrap;
      word-break: break-word;
      line-height: 1.45;
    }

    /* Bottom Input Form */
    .chat-input-area {
      padding: 0.75rem 1rem;
      background: var(--surface);
      border-top: 1.5px solid var(--border);
      display: flex;
      flex-direction: column;
      gap: 0.5rem;
      flex-shrink: 0;
    }

    .input-mode-bar {
      display: flex;
      justify-content: space-between;
      align-items: center;
      font-size: 11px;
      font-family: var(--font-mono);
    }

    .mode-pills {
      display: flex;
      align-items: center;
      gap: 0.35rem;
    }

    .mode-pill {
      cursor: pointer;
      padding: 0.2rem 0.55rem;
      border-radius: 4px;
      background: #FAF8F3;
      border: 1.5px solid var(--border);
      color: var(--text-muted);
      font-size: 10px;
      font-weight: 600;
      transition: all 0.12s;
      box-shadow: 1px 1px 0 var(--border);
    }

    .mode-pill.active {
      background: var(--neon-cyan);
      border-color: var(--border);
      color: #FFFFFF;
      font-weight: 800;
    }

    .input-row {
      display: flex;
      gap: 0.5rem;
      align-items: center;
    }

    .chat-input {
      flex: 1;
      background: #FAF8F3;
      border: 1.5px solid var(--border);
      border-radius: 6px;
      padding: 0.65rem 0.85rem;
      color: var(--text-main);
      font-family: var(--font-mono);
      font-size: 12.5px;
      outline: none;
      transition: border-color 0.15s, box-shadow 0.15s;
      box-shadow: inset 1px 1px 2px rgba(30,27,24,0.04);
    }

    .chat-input:focus {
      border-color: var(--border-focus);
    }

    .btn-send {
      background: var(--neon-cyan);
      border: 1.5px solid var(--border);
      color: #FFFFFF;
      font-family: var(--font-mono);
      font-weight: 800;
      font-size: 12px;
      padding: 0.65rem 1.15rem;
      border-radius: 6px;
      cursor: pointer;
      display: inline-flex;
      align-items: center;
      gap: 0.4rem;
      transition: all 0.15s ease;
      white-space: nowrap;
      box-shadow: 2px 2px 0 var(--border);
    }

    .btn-send:hover {
      background: #9A6F0B;
    }

    /* Modal for New Chat / Contact */
    .modal-overlay {
      position: fixed;
      top: 0; left: 0; right: 0; bottom: 0;
      background: rgba(30, 27, 24, 0.4);
      backdrop-filter: blur(4px);
      display: none;
      align-items: center;
      justify-content: center;
      z-index: 1000;
      padding: 1rem;
    }

    .modal-card {
      background: var(--surface);
      border: 1.5px solid var(--border);
      border-radius: 8px;
      width: 100%;
      max-width: 440px;
      padding: 1.25rem;
      box-shadow: 4px 4px 0 var(--border);
      display: flex;
      flex-direction: column;
      gap: 1rem;
    }

    .modal-header {
      display: flex;
      justify-content: space-between;
      align-items: center;
    }

    .modal-header h3 {
      font-size: 14px;
      font-weight: 800;
      color: var(--text-main);
      display: flex;
      align-items: center;
      gap: 0.4rem;
    }

    .modal-close {
      background: transparent;
      border: none;
      color: var(--text-muted);
      font-size: 16px;
      cursor: pointer;
    }

    .modal-tabs {
      display: flex;
      gap: 0.4rem;
      border-bottom: 1.5px solid var(--border);
      padding-bottom: 0.4rem;
    }

    .modal-tab {
      padding: 0.3rem 0.6rem;
      border-radius: 4px;
      font-size: 11px;
      font-family: var(--font-mono);
      cursor: pointer;
      color: var(--text-muted);
      border: 1.5px solid transparent;
    }

    .modal-tab.active {
      color: #FFFFFF;
      border-color: var(--border);
      background: var(--neon-cyan);
      font-weight: 800;
      box-shadow: 1px 1px 0 var(--border);
    }

    .form-group {
      display: flex;
      flex-direction: column;
      gap: 0.35rem;
    }

    .form-group label {
      font-size: 11px;
      font-family: var(--font-mono);
      color: var(--text-muted);
    }

    .form-group input {
      background: #FAF8F3;
      border: 1.5px solid var(--border);
      border-radius: 6px;
      padding: 0.5rem 0.65rem;
      color: var(--text-main);
      font-family: var(--font-mono);
      font-size: 12px;
      outline: none;
    }

    .form-group input:focus {
      border-color: var(--border-focus);
    }

    .modal-actions {
      display: flex;
      justify-content: flex-end;
      gap: 0.5rem;
      margin-top: 0.5rem;
    }

    .btn-secondary {
      background: #FFFFFF;
      border: 1.5px solid var(--border);
      color: var(--text-main);
      font-family: var(--font-mono);
      font-size: 11.5px;
      padding: 0.4rem 0.8rem;
      border-radius: 6px;
      cursor: pointer;
      box-shadow: 1.5px 1.5px 0 var(--border);
    }

    .btn-primary {
      background: var(--neon-cyan);
      border: 1.5px solid var(--border);
      color: #FFFFFF;
      font-family: var(--font-mono);
      font-weight: 800;
      font-size: 11.5px;
      padding: 0.4rem 0.8rem;
      border-radius: 6px;
      cursor: pointer;
      box-shadow: 1.5px 1.5px 0 var(--border);
    }

    /* Footer strip */
    footer.app-footer {
      display: flex;
      justify-content: space-between;
      align-items: center;
      padding: 0.4rem 0.75rem;
      font-family: var(--font-mono);
      font-size: 10px;
      color: var(--text-dim);
      flex-shrink: 0;
    }

    footer.app-footer a {
      color: var(--text-muted);
      text-decoration: none;
    }

    footer.app-footer a:hover {
      color: var(--neon-cyan);
    }

    /* Scrollbars */
    ::-webkit-scrollbar { width: 5px; height: 5px; }
    ::-webkit-scrollbar-track { background: transparent; }
    ::-webkit-scrollbar-thumb { background: #D3CDC2; border-radius: 3px; }
    ::-webkit-scrollbar-thumb:hover { background: var(--neon-cyan); }

    .btn-mobile-back {
      display: none;
    }

    @media (max-width: 768px) {
      body {
        padding: 0.4rem;
        gap: 0.4rem;
      }
      .app-header {
        flex-direction: column;
        align-items: stretch;
        gap: 0.4rem;
        padding-bottom: 0.4rem;
        margin-bottom: 0.2rem;
      }
      .header-actions {
        width: 100%;
        justify-content: space-between;
      }
      .bento-chat-layout {
        position: relative;
        height: calc(100vh - 120px);
      }
      .sidebar {
        width: 100%;
        position: absolute;
        inset: 0;
        z-index: 10;
        background: var(--surface);
      }
      .bento-chat-layout.in-chat .sidebar {
        display: none;
      }
      .main-chat-pane {
        width: 100%;
      }
      .btn-mobile-back {
        display: inline-flex !important;
        align-items: center;
        justify-content: center;
        width: 32px;
        height: 32px;
        background: #FFFFFF;
        border: 1.5px solid var(--border);
        color: var(--text-main);
        border-radius: 6px;
        font-size: 15px;
        font-weight: 800;
        cursor: pointer;
        margin-right: 0.4rem;
        flex-shrink: 0;
        box-shadow: 1.5px 1.5px 0 var(--border);
      }
      .sphinx-status-pill {
        display: none;
      }
      .chat-header {
        padding: 0.5rem 0.65rem;
      }
      .circuit-banner {
        font-size: 9px;
        padding: 0.25rem 0.5rem;
      }
      .composer-row {
        padding: 0.4rem 0.5rem;
      }
      footer.app-footer {
        display: none;
      }
    }
  </style>
</head>
<body>

  <!-- Top Global Header -->
  <header class="app-header">
    <div class="brand-wrap">
      <div class="brand-icon">💬</div>
      <div class="brand-titles">
        <h1>ZothChat <span class="tag-e2ee">3-HOP SPHINX</span></h1>
        <div class="brand-subtitle">Sovereign Decentralized E2EE Messenger</div>
      </div>
    </div>

    <div class="header-center">
      <div class="device-badge" id="device-badge">
        <span class="pulse-dot"></span>
        <span id="device-badge-text">Authenticating Node...</span>
      </div>
    </div>

    <div class="header-actions">
      <a href="https://buy.stripe.com/3cIfZg27PdKo2D64Ocfw40X" target="_blank" rel="noopener noreferrer" class="btn-coffee" title="Support open development">
        ☕ Buy Us a Coffee
      </a>
    </div>
  </header>

  <!-- Bento Dual Pane Layout -->
  <div class="bento-chat-layout">

    <!-- Left Sidebar (280px) -->
    <aside class="sidebar">
      <div class="sidebar-controls">
        <div class="search-input-wrap">
          <span class="search-icon">🔍</span>
          <input type="text" id="conv-search" placeholder="Filter channels or peers..." oninput="handleSearchFilter()">
        </div>
        <button class="btn-new-chat" onclick="openNewChatModal()">
          <span>＋</span> New Chat / Peer
        </button>
      </div>

      <div class="sidebar-list" id="sidebar-list">
        <!-- Rendered by JS -->
      </div>

      <div class="sidebar-footer">
        <button class="btn-panic" onclick="triggerPanicWipe()">
          <span>🔥</span> Panic Wipe Local
        </button>
      </div>
    </aside>

    <!-- Right Main Chat Pane -->
    <main class="main-chat-pane">
      <div class="chat-header">
        <button type="button" class="btn-mobile-back" onclick="closeChatMobile()" title="Back to Chats">←</button>
        <div class="active-recipient-info">
          <div class="active-avatar" id="active-avatar">#</div>
          <div class="active-titles">
            <div class="active-title-row">
              <span class="active-name" id="active-name">#general</span>
              <span class="active-short-id" id="active-short-id">channel</span>
            </div>
            <div class="active-subtext" id="active-subtext">Public Mesh Channel</div>
          </div>
        </div>

        <div class="chat-header-actions">
          <div class="sphinx-status-pill">
            <span class="pulse-dot"></span>
            <span>🛡️ 3-HOP SPHINX E2EE</span>
          </div>

          <div class="burn-control-wrap" title="Auto-burn timer for outgoing messages">
            <label for="burn-timer-select">⏱️</label>
            <select id="burn-timer-select">
              <option value="0">Burn: Off</option>
              <option value="10">Burn: 10s</option>
              <option value="60">Burn: 1m</option>
              <option value="3600">Burn: 1h</option>
              <option value="86400">Burn: 24h</option>
            </select>
          </div>

          <button class="btn-header-action" onclick="exportActiveTranscript()" title="Export JSON transcript">
            📥 Export
          </button>
        </div>
      </div>

      <!-- Messages Transcript -->
      <div class="transcript-container" id="transcript-container">
        <!-- Rendered by JS -->
      </div>

      <!-- Chat Input Area -->
      <div class="chat-input-area">
        <div class="input-mode-bar">
          <div class="mode-pills">
            <span class="mode-pill active" id="mode-pill-direct" onclick="setInputMode('auto')">Auto Route</span>
            <span class="mode-pill" id="mode-pill-broadcast" onclick="setInputMode('broadcast')">Broadcast to Mesh</span>
          </div>
          <span style="color:var(--text-dim);" id="key-hint">Press Enter to Transmit</span>
        </div>

        <div class="input-row">
          <input type="text" class="chat-input" id="chat-input" placeholder="Type encrypted message..." autocomplete="off">
          <button class="btn-send" id="btn-send" onclick="handleSendMessage()">
            TRANSMIT ►
          </button>
        </div>
      </div>
    </main>
  </div>

  <!-- Footer Strip -->
  <footer class="app-footer">
    <div>Engineered by NullAI Platform (@1nc0gn30) • 100% Sovereign Darknet E2EE</div>
    <div>Sphinx Mixnet 1,280B Fixed Blocks • Noise XK Protocol</div>
  </footer>

  <!-- Modal for New Chat / Contact -->
  <div class="modal-overlay" id="new-chat-modal">
    <div class="modal-card">
      <div class="modal-header">
        <h3><span>＋</span> Start New Chat / Add Peer</h3>
        <button class="modal-close" onclick="closeNewChatModal()">✕</button>
      </div>

      <div class="modal-tabs">
        <div class="modal-tab active" id="tab-channel-btn" onclick="switchModalTab('channel')"># Topic Channel</div>
        <div class="modal-tab" id="tab-peer-btn" onclick="switchModalTab('peer')">👤 Direct Peer</div>
      </div>

      <div id="tab-channel-content">
        <div class="form-group">
          <label>Topic Channel Name (without '#'):</label>
          <input type="text" id="modal-channel-input" placeholder="e.g. security, alpha, offgrid" maxlength="32">
        </div>
      </div>

      <div id="tab-peer-content" style="display:none; flex-direction:column; gap:0.75rem;">
        <div class="form-group">
          <label>Peer Alias (display name):</label>
          <input type="text" id="modal-peer-alias" placeholder="e.g. CipherNode-7" maxlength="32">
        </div>
        <div class="form-group">
          <label>Peer Address (zoth:&lt;hex&gt; or Node ID):</label>
          <input type="text" id="modal-peer-address" placeholder="zoth:7f4a... or 64-char hex">
        </div>
      </div>

      <div class="modal-actions">
        <button class="btn-secondary" onclick="closeNewChatModal()">Cancel</button>
        <button class="btn-primary" onclick="submitNewChat()">Open Conversation</button>
      </div>
    </div>
  </div>

  <script>
    // State
    let myNodeId = 'zoth:connecting';
    let myAlias = 'MeshNode';
    let activeConvId = '#general';
    let sendMode = 'auto'; // 'auto' or 'broadcast'
    let modalMode = 'channel'; // 'channel' or 'peer'
    let searchQuery = '';

    const DEFAULT_CHANNELS = [
      { id: '#general', name: '#general', type: 'channel', desc: 'Global mesh public room' },
      { id: '#dev', name: '#dev', type: 'channel', desc: 'Protocol and daemon development' },
      { id: '#trade', name: '#trade', type: 'channel', desc: 'P2P decentralized marketplace' }
    ];

    let contacts = [];
    let chatHistory = {};

    // Audio Webblip
    function playReceiveBlip() {
      try {
        const AudioContextClass = window.AudioContext || window.webkitAudioContext;
        if (!AudioContextClass) return;
        const ctx = new AudioContextClass();
        const osc = ctx.createOscillator();
        const gain = ctx.createGain();
        osc.type = 'sine';
        osc.frequency.setValueAtTime(880, ctx.currentTime);
        osc.frequency.exponentialRampToValueAtTime(1760, ctx.currentTime + 0.08);
        gain.gain.setValueAtTime(0.08, ctx.currentTime);
        gain.gain.exponentialRampToValueAtTime(0.001, ctx.currentTime + 0.08);
        osc.connect(gain);
        gain.connect(ctx.destination);
        osc.start();
        osc.stop(ctx.currentTime + 0.08);
      } catch (err) {}
    }

    // Storage Management
    function loadStorage() {
      try {
        const savedContacts = localStorage.getItem('zoth_chat_contacts');
        contacts = savedContacts ? JSON.parse(savedContacts) : [];

        const savedHistory = localStorage.getItem('zoth_chat_history');
        chatHistory = savedHistory ? JSON.parse(savedHistory) : {};

        const savedActive = localStorage.getItem('zoth_chat_active');
        if (savedActive) activeConvId = savedActive;
      } catch (err) {
        contacts = [];
        chatHistory = {};
      }

      // Ensure default channels exist in history
      DEFAULT_CHANNELS.forEach(function(c) {
        if (!chatHistory[c.id]) {
          chatHistory[c.id] = [
            {
              id: 'init-' + c.id,
              senderId: 'zoth:system',
              senderAlias: 'SphinxRouter',
              text: 'Channel ' + c.id + ' initialized. End-to-end encrypted Sphinx mixnet active.',
              timestamp: Date.now() - 3600000,
              burnSec: 0,
              expiresAt: null,
              isOutgoing: false
            }
          ];
        }
      });
    }

    function saveStorage() {
      try {
        localStorage.setItem('zoth_chat_contacts', JSON.stringify(contacts));
        localStorage.setItem('zoth_chat_history', JSON.stringify(chatHistory));
        localStorage.setItem('zoth_chat_active', activeConvId);
      } catch (err) {}
    }

    // Device Badge
    function updateDeviceBadge() {
      const badgeText = document.getElementById('device-badge-text');
      const shortId = myNodeId.length > 18 ? myNodeId.substring(0, 14) + '..' : myNodeId;
      badgeText.textContent = myAlias + ' (' + shortId + ')';
    }

    // Conversations List Rendering
    function renderConversations() {
      const listContainer = document.getElementById('sidebar-list');
      listContainer.innerHTML = '';

      const q = searchQuery.toLowerCase().trim();

      // Channels Section
      const filteredChannels = DEFAULT_CHANNELS.filter(function(c) {
        return !q || c.id.toLowerCase().indexOf(q) !== -1 || c.desc.toLowerCase().indexOf(q) !== -1;
      });

      if (filteredChannels.length > 0) {
        const titleEl = document.createElement('div');
        titleEl.className = 'sidebar-section-title';
        titleEl.textContent = 'Topic Channels';
        listContainer.appendChild(titleEl);

        filteredChannels.forEach(function(ch) {
          listContainer.appendChild(createConvElement(ch));
        });
      }

      // Direct Peers Section
      const filteredPeers = contacts.filter(function(p) {
        return !q || p.name.toLowerCase().indexOf(q) !== -1 || p.id.toLowerCase().indexOf(q) !== -1;
      });

      if (filteredPeers.length > 0) {
        const titlePeers = document.createElement('div');
        titlePeers.className = 'sidebar-section-title';
        titlePeers.style.marginTop = '0.5rem';
        titlePeers.textContent = 'Direct Peers (' + filteredPeers.length + ')';
        listContainer.appendChild(titlePeers);

        filteredPeers.forEach(function(peer) {
          listContainer.appendChild(createConvElement(peer));
        });
      } else if (contacts.length === 0 && !q) {
        const emptyPeers = document.createElement('div');
        emptyPeers.style.padding = '0.5rem';
        emptyPeers.style.fontSize = '10.5px';
        emptyPeers.style.color = 'var(--text-dim)';
        emptyPeers.style.fontFamily = 'var(--font-mono)';
        emptyPeers.textContent = 'No direct peers yet. Click ＋ New Chat to add one.';
        listContainer.appendChild(emptyPeers);
      }
    }

    function createConvElement(conv) {
      const item = document.createElement('div');
      item.className = 'conv-item' + (conv.id === activeConvId ? ' active' : '');
      item.onclick = function() {
        selectConversation(conv.id);
      };

      const isChan = conv.type === 'channel';
      const avatar = document.createElement('div');
      avatar.className = 'conv-avatar' + (isChan ? ' channel' : '');
      avatar.textContent = isChan ? '#' : (conv.name ? conv.name.substring(0, 1).toUpperCase() : 'P');

      const details = document.createElement('div');
      details.className = 'conv-details';

      const rowTop = document.createElement('div');
      rowTop.className = 'conv-row-top';

      const nameEl = document.createElement('span');
      nameEl.className = 'conv-name';
      nameEl.textContent = conv.name;

      const timeEl = document.createElement('span');
      timeEl.className = 'conv-time';

      const msgs = chatHistory[conv.id] || [];
      const lastMsg = msgs.length > 0 ? msgs[msgs.length - 1] : null;

      if (lastMsg) {
        const d = new Date(lastMsg.timestamp);
        timeEl.textContent = formatTime(d);
      }

      rowTop.appendChild(nameEl);
      rowTop.appendChild(timeEl);

      const rowBottom = document.createElement('div');
      rowBottom.className = 'conv-row-bottom';

      const snippetEl = document.createElement('span');
      snippetEl.className = 'conv-last-msg';
      snippetEl.textContent = lastMsg ? lastMsg.text : (conv.desc || 'Encrypted Sphinx channel');

      rowBottom.appendChild(snippetEl);

      if (!isChan) {
        const dot = document.createElement('span');
        dot.className = 'contact-status-dot';
        rowTop.appendChild(dot);
      }

      details.appendChild(rowTop);
      details.appendChild(rowBottom);

      item.appendChild(avatar);
      item.appendChild(details);

      return item;
    }

    function selectConversation(id) {
      activeConvId = id;
      saveStorage();
      renderConversations();
      updateMainHeader();
      renderMessages();
      const layout = document.querySelector('.bento-chat-layout');
      if (layout) layout.classList.add('in-chat');
      document.getElementById('chat-input').focus();
    }

    function closeChatMobile() {
      const layout = document.querySelector('.bento-chat-layout');
      if (layout) layout.classList.remove('in-chat');
    }

    function updateMainHeader() {
      const isChan = activeConvId.startsWith('#');
      const avatarEl = document.getElementById('active-avatar');
      const nameEl = document.getElementById('active-name');
      const shortIdEl = document.getElementById('active-short-id');
      const subtextEl = document.getElementById('active-subtext');

      if (isChan) {
        avatarEl.textContent = '#';
        avatarEl.style.color = 'var(--neon-emerald)';
        avatarEl.style.borderColor = 'var(--neon-emerald)';
        nameEl.textContent = activeConvId;
        shortIdEl.textContent = 'topic: ' + activeConvId.substring(1);
        subtextEl.textContent = 'GossipSub Topic • 3-Hop Sphinx Mixnet Onion Broadcast';
      } else {
        const peer = contacts.find(function(p) { return p.id === activeConvId; });
        const alias = peer ? peer.name : 'Unknown Peer';
        avatarEl.textContent = alias.substring(0, 1).toUpperCase();
        avatarEl.style.color = 'var(--neon-cyan)';
        avatarEl.style.borderColor = 'var(--neon-cyan)';
        nameEl.textContent = alias;
        const shortAddr = activeConvId.length > 14 ? activeConvId.substring(0, 12) + '..' : activeConvId;
        shortIdEl.textContent = shortAddr;
        subtextEl.textContent = 'Direct E2EE Sphinx Stream • Noise XK Handshake';
      }
    }

    // Message Transcript Rendering
    function renderMessages() {
      const container = document.getElementById('transcript-container');
      container.innerHTML = '';

      const msgs = chatHistory[activeConvId] || [];

      if (msgs.length === 0) {
        const empty = document.createElement('div');
        empty.className = 'transcript-empty';
        empty.innerHTML = '<div class="empty-icon">🛡️</div>' +
          '<h3>No Messages in This Channel</h3>' +
          '<p>Transmissions on this channel are end-to-end encrypted via Sphinx 1,280B onion packets with zero centralized servers.</p>';
        container.appendChild(empty);
        return;
      }

      const now = Date.now();

      msgs.forEach(function(msg) {
        const card = document.createElement('div');
        card.className = 'message-card ' + (msg.isOutgoing ? 'outgoing' : 'incoming');
        card.id = 'msg-el-' + msg.id;

        const headerRow = document.createElement('div');
        headerRow.className = 'msg-header-row';

        const senderEl = document.createElement('span');
        senderEl.className = 'msg-sender';
        const senderShort = msg.senderId.length > 14 ? msg.senderId.substring(0, 10) + '..' : msg.senderId;
        senderEl.textContent = (msg.isOutgoing ? 'me' : msg.senderAlias) + ' (' + senderShort + ')';

        const metaRight = document.createElement('div');
        metaRight.className = 'msg-meta-right';

        if (msg.expiresAt) {
          const burnBadge = document.createElement('span');
          burnBadge.className = 'msg-burn-badge';
          burnBadge.id = 'burn-badge-' + msg.id;
          const remainingSec = Math.max(0, Math.ceil((msg.expiresAt - now) / 1000));
          burnBadge.textContent = '🔥 ' + remainingSec + 's';
          metaRight.appendChild(burnBadge);
        }

        const timeSpan = document.createElement('span');
        timeSpan.textContent = formatTime(new Date(msg.timestamp));
        metaRight.appendChild(timeSpan);

        headerRow.appendChild(senderEl);
        headerRow.appendChild(metaRight);

        const bodyEl = document.createElement('div');
        bodyEl.className = 'msg-body';
        bodyEl.textContent = msg.text;

        card.appendChild(headerRow);
        card.appendChild(bodyEl);
        container.appendChild(card);
      });

      container.scrollTop = container.scrollHeight;
    }

    function updateBurnCountdowns() {
      const msgs = chatHistory[activeConvId] || [];
      const now = Date.now();

      msgs.forEach(function(msg) {
        if (msg.expiresAt) {
          const badge = document.getElementById('burn-badge-' + msg.id);
          if (badge) {
            const remainingSec = Math.max(0, Math.ceil((msg.expiresAt - now) / 1000));
            badge.textContent = '🔥 ' + remainingSec + 's';
          }
        }
      });
    }

    // Burn Timer Check Loop
    function checkBurnTimers() {
      const now = Date.now();
      let changed = false;

      for (const convId in chatHistory) {
        if (!chatHistory.hasOwnProperty(convId)) continue;
        const initialCount = chatHistory[convId].length;
        chatHistory[convId] = chatHistory[convId].filter(function(m) {
          return !m.expiresAt || m.expiresAt > now;
        });
        if (chatHistory[convId].length !== initialCount) {
          changed = true;
        }
      }

      if (changed) {
        saveStorage();
        renderMessages();
        renderConversations();
      } else {
        updateBurnCountdowns();
      }
    }

    setInterval(checkBurnTimers, 1000);

    // Send Message
    function handleSendMessage() {
      const input = document.getElementById('chat-input');
      const text = input.value.trim();
      if (!text) return;

      const burnSelect = document.getElementById('burn-timer-select');
      const burnSec = parseInt(burnSelect.value, 10) || 0;
      const now = Date.now();

      const msgObj = {
        id: 'msg-' + now + '-' + Math.floor(Math.random() * 100000),
        senderId: myNodeId,
        senderAlias: myAlias,
        text: text,
        timestamp: now,
        burnSec: burnSec,
        expiresAt: burnSec > 0 ? (now + burnSec * 1000) : null,
        isOutgoing: true
      };

      if (!chatHistory[activeConvId]) {
        chatHistory[activeConvId] = [];
      }
      chatHistory[activeConvId].push(msgObj);
      saveStorage();
      renderMessages();
      renderConversations();
      input.value = '';

      // Post message to parent shell
      if (sendMode === 'broadcast') {
        window.parent.postMessage({
          type: 'ZOTH_BROADCAST',
          message: text
        }, '*');
      } else if (activeConvId.startsWith('#')) {
        const channelName = activeConvId.substring(1);
        window.parent.postMessage({
          type: 'ZOTH_TOPIC_PUBLISH',
          topic: channelName,
          message: text
        }, '*');
      } else {
        // Direct peer
        window.parent.postMessage({
          type: 'ZOTH_SEND_MESSAGE',
          destId: activeConvId,
          payload: text
        }, '*');
      }
    }

    function setInputMode(mode) {
      sendMode = mode;
      document.getElementById('mode-pill-direct').className = 'mode-pill' + (mode === 'auto' ? ' active' : '');
      document.getElementById('mode-pill-broadcast').className = 'mode-pill' + (mode === 'broadcast' ? ' active' : '');
      const btn = document.getElementById('btn-send');
      if (mode === 'broadcast') {
        btn.textContent = 'BROADCAST ►';
        btn.style.borderColor = 'var(--neon-amber)';
        btn.style.color = 'var(--neon-amber)';
      } else {
        btn.textContent = 'TRANSMIT ►';
        btn.style.borderColor = 'var(--neon-cyan)';
        btn.style.color = 'var(--neon-cyan)';
      }
    }

    // Search Filter
    function handleSearchFilter() {
      searchQuery = document.getElementById('conv-search').value;
      renderConversations();
    }

    // Modals
    function openNewChatModal() {
      document.getElementById('new-chat-modal').style.display = 'flex';
      switchModalTab('channel');
    }

    function closeNewChatModal() {
      document.getElementById('new-chat-modal').style.display = 'none';
    }

    function switchModalTab(tab) {
      modalMode = tab;
      const tabChanBtn = document.getElementById('tab-channel-btn');
      const tabPeerBtn = document.getElementById('tab-peer-btn');
      const chanContent = document.getElementById('tab-channel-content');
      const peerContent = document.getElementById('tab-peer-content');

      if (tab === 'channel') {
        tabChanBtn.className = 'modal-tab active';
        tabPeerBtn.className = 'modal-tab';
        chanContent.style.display = 'block';
        peerContent.style.display = 'none';
        document.getElementById('modal-channel-input').focus();
      } else {
        tabChanBtn.className = 'modal-tab';
        tabPeerBtn.className = 'modal-tab active';
        chanContent.style.display = 'none';
        peerContent.style.display = 'flex';
        document.getElementById('modal-peer-alias').focus();
      }
    }

    function submitNewChat() {
      if (modalMode === 'channel') {
        let name = document.getElementById('modal-channel-input').value.trim().toLowerCase();
        if (!name) return;
        if (!name.startsWith('#')) name = '#' + name;
        if (!chatHistory[name]) {
          chatHistory[name] = [
            {
              id: 'init-' + name,
              senderId: 'zoth:system',
              senderAlias: 'SphinxRouter',
              text: 'Custom channel ' + name + ' created. 3-hop Sphinx onion routing engaged.',
              timestamp: Date.now(),
              burnSec: 0,
              expiresAt: null,
              isOutgoing: false
            }
          ];
        }
        // Add to channels list if not already there
        const exists = DEFAULT_CHANNELS.some(function(c) { return c.id === name; });
        if (!exists) {
          DEFAULT_CHANNELS.push({ id: name, name: name, type: 'channel', desc: 'Custom topic channel' });
        }
        closeNewChatModal();
        selectConversation(name);
      } else {
        const alias = document.getElementById('modal-peer-alias').value.trim();
        let addr = document.getElementById('modal-peer-address').value.trim();
        if (!alias || !addr) {
          alert('Please enter both peer alias and address.');
          return;
        }
        if (!addr.startsWith('zoth:')) addr = 'zoth:' + addr;

        const existing = contacts.find(function(c) { return c.id === addr; });
        if (!existing) {
          contacts.push({ id: addr, name: alias, type: 'peer' });
        }
        if (!chatHistory[addr]) {
          chatHistory[addr] = [
            {
              id: 'init-' + addr,
              senderId: 'zoth:system',
              senderAlias: 'SphinxRouter',
              text: 'Direct E2EE session initiated with ' + alias + ' (' + addr.substring(0, 14) + '..).',
              timestamp: Date.now(),
              burnSec: 0,
              expiresAt: null,
              isOutgoing: false
            }
          ];
        }
        closeNewChatModal();
        saveStorage();
        selectConversation(addr);
      }
    }

    // Export Transcript
    function exportActiveTranscript() {
      const msgs = chatHistory[activeConvId] || [];
      const payload = {
        app: 'ZothChat Sovereign E2EE Messenger',
        exportedAt: new Date().toISOString(),
        conversationId: activeConvId,
        encryption: '3-Hop Sphinx Mixnet Onion Routing (Noise XK)',
        messageCount: msgs.length,
        messages: msgs
      };

      const dataStr = 'data:text/json;charset=utf-8,' + encodeURIComponent(JSON.stringify(payload, null, 2));
      const downloadAnchor = document.createElement('a');
      downloadAnchor.setAttribute('href', dataStr);
      downloadAnchor.setAttribute('download', 'zoth-chat-' + activeConvId.replace(/[^a-zA-Z0-9_\-]/g, '_') + '.json');
      document.body.appendChild(downloadAnchor);
      downloadAnchor.click();
      downloadAnchor.remove();
    }

    // Panic Wipe
    function triggerPanicWipe() {
      const confirmed = confirm('PANIC WIPE: Permanently erase all local messages, contacts, and chat history? This cannot be undone.');
      if (!confirmed) return;

      localStorage.removeItem('zoth_chat_contacts');
      localStorage.removeItem('zoth_chat_history');
      localStorage.removeItem('zoth_chat_active');

      contacts = [];
      chatHistory = {};
      activeConvId = '#general';

      loadStorage();
      renderConversations();
      updateMainHeader();
      renderMessages();

      alert('Local storage purged. Amnesic state restored.');
    }

    // Parent Message Protocol Integration
    window.addEventListener('message', function(e) {
      if (!e.data || !e.data.type) return;

      if (e.data.type === 'ZOTH_AUTH_SUCCESS') {
        const auth = e.data.auth || e.data;
        myNodeId = auth.node_id || auth.pubKey || auth.peerId || myNodeId;
        myAlias = auth.alias || myAlias;
        updateDeviceBadge();
      } else if (e.data.type === 'ZOTH_INCOMING_FRAME') {
        handleIncomingFrame(e.data.frame || e.data);
      }
    });

    function handleIncomingFrame(frame) {
      if (!frame) return;

      const senderId = frame.from_id || frame.sender || 'zoth:unknown_peer';
      const senderAlias = frame.from_alias || frame.alias || 'Peer';
      let content = frame.content || frame.payload || frame.message || '';
      let targetConv = activeConvId;

      if (frame.topic) {
        targetConv = '#' + frame.topic.replace(/^#/, '');
      } else {
        const topicMatch = String(content).match(/^\[#([a-zA-Z0-9_\-]+)\]\s*(.*)$/);
        if (topicMatch) {
          targetConv = '#' + topicMatch[1].toLowerCase();
          content = topicMatch[2];
        } else if (senderId && senderId !== myNodeId) {
          targetConv = senderId;
          // Add peer to contacts if not known
          const known = contacts.some(function(c) { return c.id === senderId; });
          if (!known) {
            contacts.push({ id: senderId, name: senderAlias, type: 'peer' });
          }
        }
      }

      // Burn timer metadata if present
      let burnSec = 0;
      if (frame.burnSec) burnSec = parseInt(frame.burnSec, 10) || 0;

      const now = Date.now();
      const newMsg = {
        id: 'in-' + now + '-' + Math.floor(Math.random() * 100000),
        senderId: senderId,
        senderAlias: senderAlias,
        text: content,
        timestamp: frame.timestamp ? new Date(frame.timestamp).getTime() : now,
        burnSec: burnSec,
        expiresAt: burnSec > 0 ? (now + burnSec * 1000) : null,
        isOutgoing: false
      };

      if (!chatHistory[targetConv]) {
        chatHistory[targetConv] = [];
      }
      chatHistory[targetConv].push(newMsg);

      saveStorage();
      playReceiveBlip();
      renderConversations();

      if (targetConv === activeConvId) {
        renderMessages();
      }
    }

    function formatTime(d) {
      if (isNaN(d.getTime())) return '';
      const hh = String(d.getHours()).padStart(2, '0');
      const mm = String(d.getMinutes()).padStart(2, '0');
      const ss = String(d.getSeconds()).padStart(2, '0');
      return hh + ':' + mm + ':' + ss;
    }

    // Keyboard handling
    document.getElementById('chat-input').addEventListener('keydown', function(e) {
      if (e.key === 'Enter' && !e.shiftKey) {
        e.preventDefault();
        handleSendMessage();
      }
    });

    // Startup Initialization
    loadStorage();
    updateMainHeader();
    renderConversations();
    renderMessages();

    // Request ambient auth from parent shell
    try {
      window.parent.postMessage({ type: 'ZOTH_REQUEST_AUTH', appSlug: 'zoth-chat' }, '*');
    } catch (err) {}
  </script>
</body>
</html>
`

// StarterAppZothChat exports the raw HTML content of the ZothChat starter app.
const StarterAppZothChat = starterAppZothChat
