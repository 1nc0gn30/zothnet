const { app, BrowserWindow, Menu, shell } = require('electron');
const path = require('path');
const http = require('http');
const { spawn } = require('child_process');
const fs = require('fs');

let mainWindow = null;
let daemonProcess = null;
const ZOTHNET_PORT = 9900;
const ZOTHNET_URL = `http://127.0.0.1:${ZOTHNET_PORT}/`;

// =============================================================================
// HARDENED CHROMIUM PRIVACY & SECURITY FLAGS
// =============================================================================
// Disable background telemetry, tracking, cloud autofill, and WebRTC IP leaks
app.commandLine.appendSwitch('disable-breakpad');
app.commandLine.appendSwitch('disable-component-update');
app.commandLine.appendSwitch('disable-domain-reliability');
app.commandLine.appendSwitch('disable-sync');
app.commandLine.appendSwitch('disable-speech-api');
app.commandLine.appendSwitch('disable-webrtc-hw-decoding');
app.commandLine.appendSwitch('disable-webrtc-hw-encoding');
app.commandLine.appendSwitch('enforce-webrtc-ip-permission-check');
app.commandLine.appendSwitch('force-webrtc-ip-handling-policy', 'disable_non_proxied_udp');
app.commandLine.appendSwitch('disable-features', 'AutofillServerCommunication,OptimizationHints,MediaRouter,DialMediaRouteProvider');

// Guarantee single instance
const gotTheLock = app.requestSingleInstanceLock();
if (!gotTheLock) {
  app.quit();
} else {
  app.on('second-instance', () => {
    if (mainWindow) {
      if (mainWindow.isMinimized()) mainWindow.restore();
      mainWindow.focus();
    }
  });
}

// Check if ZothNet daemon is already active on port 9900
function checkDaemonActive() {
  return new Promise((resolve) => {
    const req = http.get(`http://127.0.0.1:${ZOTHNET_PORT}/api/status`, (res) => {
      resolve(res.statusCode === 200);
    });
    req.on('error', () => resolve(false));
    req.setTimeout(500, () => {
      req.destroy();
      resolve(false);
    });
  });
}

// Start local daemon if not currently running
async function ensureDaemon() {
  const isRunning = await checkDaemonActive();
  if (isRunning) {
    console.log('[ZothNet Chromium] Existing ZothNet daemon detected on port 9900.');
    return;
  }

  // Find zothnet binary
  const binaryLocations = [
    path.join(__dirname, '..', 'bin', 'zothnet'),
    path.join(__dirname, '..', 'bin', 'zothnet-linux-amd64'),
    '/usr/local/bin/zothnet',
    'zothnet'
  ];

  let targetBinary = null;
  for (const loc of binaryLocations) {
    if (fs.existsSync(loc)) {
      targetBinary = loc;
      break;
    }
  }

  if (targetBinary) {
    console.log(`[ZothNet Chromium] Spawning sovereign daemon: ${targetBinary}`);
    daemonProcess = spawn(targetBinary, ['run', '--web', `127.0.0.1:${ZOTHNET_PORT}`], {
      detached: false,
      stdio: 'ignore'
    });
    daemonProcess.unref();

    // Poll until ready
    for (let i = 0; i < 20; i++) {
      await new Promise((r) => setTimeout(r, 200));
      if (await checkDaemonActive()) {
        console.log('[ZothNet Chromium] Daemon started successfully.');
        break;
      }
    }
  } else {
    console.warn('[ZothNet Chromium] Daemon binary not found; expecting external background service.');
  }
}

function createWindow() {
  mainWindow = new BrowserWindow({
    width: 1440,
    height: 920,
    minWidth: 960,
    minHeight: 640,
    title: 'ZothNet Sovereign Browser • Darknet Mesh & App Engine',
    backgroundColor: '#080B10',
    show: false,
    webPreferences: {
      sandbox: true,
      contextIsolation: true,
      nodeIntegration: false,
      nodeIntegrationInSubFrames: false,
      webSecurity: true,
      allowRunningInsecureContent: false,
      devTools: true
    }
  });

  // Load ZothNet Web Shell
  mainWindow.loadURL(ZOTHNET_URL);

  mainWindow.once('ready-to-show', () => {
    mainWindow.show();
  });

  // Handle external clearnet links securely in user default browser (never compromise darknet session)
  mainWindow.webContents.setWindowOpenHandler(({ url }) => {
    if (url.startsWith('https://buy.stripe.com') || url.startsWith('https://github.com')) {
      shell.openExternal(url);
    }
    return { action: 'deny' };
  });

  // Custom minimal application menu
  const menuTemplate = [
    {
      label: 'ZothNet',
      submenu: [
        { label: 'About ZothNet', click: () => mainWindow.loadURL(`${ZOTHNET_URL}#radar`) },
        { type: 'separator' },
        { label: 'Quit ZothNet Browser', accelerator: 'CmdOrCtrl+Q', click: () => app.quit() }
      ]
    },
    {
      label: 'Navigation',
      submenu: [
        { label: 'Reload Mesh', accelerator: 'CmdOrCtrl+R', click: () => mainWindow.reload() },
        { label: 'Force Reload', accelerator: 'CmdOrCtrl+Shift+R', click: () => mainWindow.webContents.reloadIgnoringCache() },
        { label: 'Toggle Full Screen', accelerator: 'F11', click: () => mainWindow.setFullScreen(!mainWindow.isFullScreen()) },
        { type: 'separator' },
        { label: 'Mesh Radar', click: () => mainWindow.webContents.executeJavaScript('navigateTo("zoth://radar")') },
        { label: 'Sovereign Store', click: () => mainWindow.webContents.executeJavaScript('navigateTo("zoth://storefront")') },
        { label: 'App Studio', click: () => mainWindow.webContents.executeJavaScript('navigateTo("zoth://studio")') },
        { label: 'Cadet Academy Course', click: () => mainWindow.webContents.executeJavaScript('openAcademyCourse()') }
      ]
    },
    {
      label: 'Developer',
      submenu: [
        { label: 'Toggle Developer Tools', accelerator: 'CmdOrCtrl+Shift+I', click: () => mainWindow.webContents.toggleDevTools() }
      ]
    }
  ];

  const menu = Menu.buildFromTemplate(menuTemplate);
  Menu.setApplicationMenu(menu);

  mainWindow.on('closed', () => {
    mainWindow = null;
  });
}

app.whenReady().then(async () => {
  await ensureDaemon();
  createWindow();

  app.on('activate', () => {
    if (BrowserWindow.getAllWindows().length === 0) {
      createWindow();
    }
  });
});

app.on('window-all-closed', () => {
  if (process.platform !== 'darwin') {
    app.quit();
  }
});

app.on('will-quit', () => {
  if (daemonProcess) {
    try {
      daemonProcess.kill();
    } catch (e) {}
  }
});
