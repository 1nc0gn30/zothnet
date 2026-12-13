#!/usr/bin/env node
/**
 * ZothNet Automated Headless Verification Engine
 * 
 * Tests:
 * 1. Triple-viewport responsiveness (375x667, 768x1024, 1440x900)
 * 2. Zero console errors across core routes (radar, storefront, studio, apps, keys, search)
 * 3. CRT mode toggles (P31 GREEN, P3 AMBER, OFF)
 * 4. SFX toggles (SFX: ON, SFX: OFF)
 * 5. Layout invariants & DOM integrity
 * 6. Visual verification screenshots
 */

import { spawn } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const SCRIPT_DIR = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(SCRIPT_DIR, '..');
const TARGET_URL = process.env.ZOTHNET_URL || 'http://127.0.0.1:9900/';
const CDP_PORT = Number(process.env.CDP_PORT || 9225);
const USER_DATA_DIR = `/tmp/zothnet-verify-${Date.now()}`;
const SCREENSHOT_DIR = process.env.VERIFY_SHOTS_DIR
  ? path.resolve(process.env.VERIFY_SHOTS_DIR)
  : path.join(REPO_ROOT, 'verification_shots');

if (!fs.existsSync(SCREENSHOT_DIR)) {
  fs.mkdirSync(SCREENSHOT_DIR, { recursive: true });
}

const results = {
  target: TARGET_URL,
  timestamp: new Date().toISOString(),
  viewports: {},
  routes: {},
  crtToggles: {},
  sfxToggles: {},
  screenshots: [],
  consoleErrors: [],
  consoleWarnings: [],
  uncaughtExceptions: [],
  allPassed: true
};

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

console.log(`[ZothNet Headless Verifier] Starting verification against ${TARGET_URL}...`);

const chrome = spawn('google-chrome', [
  '--headless=new',
  `--remote-debugging-port=${CDP_PORT}`,
  '--no-first-run',
  '--no-default-browser-check',
  '--autoplay-policy=no-user-gesture-required',
  '--mute-audio',
  '--renderer-process-limit=2',
  `--user-data-dir=${USER_DATA_DIR}`,
  'about:blank'
], { stdio: 'ignore' });

function cleanup() {
  try {
    chrome.kill('SIGTERM');
  } catch (e) {}
  try {
    fs.rmSync(USER_DATA_DIR, { recursive: true, force: true });
  } catch (e) {}
}

process.on('exit', cleanup);
process.on('SIGINT', () => { cleanup(); process.exit(1); });
process.on('SIGTERM', () => { cleanup(); process.exit(1); });

let ws;
let seq = 0;
const pending = new Map();

async function connectCDP() {
  for (let i = 0; i < 40; i++) {
    try {
      const res = await fetch(`http://127.0.0.1:${CDP_PORT}/json`);
      const targets = await res.json();
      const page = targets.find(t => t.type === 'page');
      if (page && page.webSocketDebuggerUrl) {
        ws = new WebSocket(page.webSocketDebuggerUrl);
        break;
      }
    } catch (e) {
      // Chrome starting up
    }
    await sleep(200);
  }

  if (!ws) {
    throw new Error('Failed to connect to Chrome DevTools WebSocket endpoint.');
  }

  await new Promise((resolve, reject) => {
    ws.addEventListener('open', resolve);
    ws.addEventListener('error', reject);
  });

  ws.addEventListener('message', (event) => {
    const msg = JSON.parse(event.data);
    if (msg.id && pending.has(msg.id)) {
      pending.get(msg.id)(msg);
      pending.delete(msg.id);
    }

    if (msg.method === 'Runtime.exceptionThrown') {
      const details = msg.params.exceptionDetails;
      const desc = details.exception?.description || details.text;
      results.uncaughtExceptions.push(desc);
      results.allPassed = false;
      console.error(`[EXCEPTION] ${desc}`);
    }

    if (msg.method === 'Runtime.consoleAPICalled') {
      const type = msg.params.type;
      const text = msg.params.args.map(a => a.value ?? a.description ?? JSON.stringify(a)).join(' ');
      if (type === 'error') {
        results.consoleErrors.push(text);
        results.allPassed = false;
        console.error(`[CONSOLE ERROR] ${text}`);
      } else if (type === 'warning') {
        results.consoleWarnings.push(text);
      }
    }
  });
}

function sendCDP(method, params = {}) {
  return new Promise((resolve) => {
    const id = ++seq;
    pending.set(id, resolve);
    ws.send(JSON.stringify({ id, method, params }));
  });
}

async function evaluate(expression) {
  const res = await sendCDP('Runtime.evaluate', {
    expression,
    returnByValue: true,
    awaitPromise: true
  });
  return res.result?.result?.value;
}

async function setViewport(width, height, isMobile = false) {
  await sendCDP('Emulation.setDeviceMetricsOverride', {
    width,
    height,
    deviceScaleFactor: isMobile ? 2 : 1,
    mobile: isMobile
  });
  await sendCDP('Emulation.setVisibleSize', { width, height });
  await sleep(150);
}

async function captureScreenshot(filename) {
  const shot = await sendCDP('Page.captureScreenshot', { format: 'png' });
  if (shot.result?.data) {
    const filePath = path.join(SCREENSHOT_DIR, filename);
    fs.writeFileSync(filePath, Buffer.from(shot.result.data, 'base64'));
    results.screenshots.push(filePath);
    return filePath;
  }
  return null;
}

async function run() {
  try {
    await connectCDP();
    console.log('[ZothNet Headless Verifier] Connected to Chrome CDP.');

    await sendCDP('Runtime.enable');
    await sendCDP('Page.enable');
    await sendCDP('DOM.enable');

    console.log(`[ZothNet Headless Verifier] Navigating to ${TARGET_URL}...`);
    await sendCDP('Page.navigate', { url: TARGET_URL });
    await sleep(1500);

    // Dismiss first-time academy modal so it does not block navigation
    await evaluate(`
      if (typeof closeAcademyCourse === 'function') {
        closeAcademyCourse();
      }
    `);
    await sleep(200);

    // =========================================================================
    // 1. Triple-Viewport Responsiveness
    // =========================================================================
    console.log('\n--- 1. Triple-Viewport Responsiveness Tests ---');
    const viewports = [
      { name: 'mobile', width: 375, height: 667, mobile: true },
      { name: 'tablet', width: 768, height: 1024, mobile: true },
      { name: 'desktop', width: 1440, height: 900, mobile: false }
    ];

    for (const vp of viewports) {
      await setViewport(vp.width, vp.height, vp.mobile);
      const shotFile = `viewport_${vp.name}_${vp.width}x${vp.height}.png`;
      await captureScreenshot(shotFile);

      const metrics = await evaluate(`
        ({
          clientWidth: document.documentElement.clientWidth,
          scrollWidth: document.documentElement.scrollWidth,
          clientHeight: document.documentElement.clientHeight,
          scrollHeight: document.documentElement.scrollHeight,
          buttonCount: document.querySelectorAll('button').length,
          tabCount: document.querySelectorAll('.browser-tab').length,
          hasBodyText: (document.body.innerText || '').length > 50,
          omnibarVisible: !!document.getElementById('omnibar-input'),
          hasHorizontalOverflow: document.documentElement.scrollWidth > document.documentElement.clientWidth
        })
      `);

      const passed = metrics && metrics.buttonCount > 0 && metrics.hasBodyText && !metrics.hasHorizontalOverflow;
      results.viewports[vp.name] = {
        viewport: `${vp.width}x${vp.height}`,
        ...metrics,
        screenshot: shotFile,
        passed
      };

      if (!passed) results.allPassed = false;
      console.log(`  [${vp.name.toUpperCase()} ${vp.width}x${vp.height}] passed=${passed} buttons=${metrics.buttonCount} tabs=${metrics.tabCount} horizontalOverflow=${metrics.hasHorizontalOverflow}`);
    }

    // Reset to Desktop for route tests
    await setViewport(1440, 900, false);

    // =========================================================================
    // 2. Core Routes Verification
    // =========================================================================
    console.log('\n--- 2. Core Routes Zero-Console-Error Verification ---');
    const routes = [
      { route: 'zoth://radar', expectedPageId: 'page-radar' },
      { route: 'zoth://storefront', expectedPageId: 'page-storefront' },
      { route: 'zoth://studio', expectedPageId: 'page-studio' },
      { route: 'zoth://apps', expectedPageId: 'page-apps' },
      { route: 'zoth://keys', expectedPageId: 'page-keys' },
      { route: 'zoth://search', expectedPageId: 'page-search' },
      { route: 'zoth://dht', expectedPageId: 'page-dht' },
      { route: 'zoth://zoth-chat', expectedPageId: 'page-custom-app' },
      { route: 'zoth://zoth-wallet', expectedPageId: 'page-custom-app' },
      { route: 'zoth://names', expectedPageId: 'page-custom-app' }
    ];

    for (const r of routes) {
      const errCountBefore = results.consoleErrors.length + results.uncaughtExceptions.length;
      
      // Execute route navigation
      await evaluate(`
        (function() {
          navigateTo('${r.route}');
        })()
      `);

      // Settle scramble decode (220ms duration) and DOM updates
      await sleep(350);

      const navState = await evaluate(`
        (function() {
          const page = document.getElementById('${r.expectedPageId}');
          const omnibar = document.getElementById('omnibar-input');
          const activeTab = document.querySelector('.browser-tab.active');
          return {
            pageFound: !!page,
            pageActive: page ? page.classList.contains('active') : false,
            omnibarValue: omnibar ? omnibar.value : null,
            activeTabUrl: activeTab ? activeTab.getAttribute('data-url') : null
          };
        })()
      `);

      const errCountAfter = results.consoleErrors.length + results.uncaughtExceptions.length;
      const newErrors = errCountAfter - errCountBefore;
      const omnibarMatch = navState.omnibarValue === r.route;
      const passed = navState.pageFound && navState.pageActive && omnibarMatch && newErrors === 0;

      results.routes[r.route] = {
        ...navState,
        omnibarMatch,
        newErrors,
        passed
      };

      if (!passed) results.allPassed = false;
      console.log(`  [ROUTE ${r.route}] passed=${passed} pageActive=${navState.pageActive} omnibar="${navState.omnibarValue}" newErrors=${newErrors}`);
    }

    // =========================================================================
    // 3. CRT Mode Toggles (P31 GREEN, P3 AMBER, OFF)
    // =========================================================================
    console.log('\n--- 3. CRT Phosphor Mode Toggles Verification ---');

    // Reset CRT to OFF first
    await evaluate(`
      currentCrtMode = 'off';
      applyCrtMode();
    `);

    // Step 1: Cycle to P31 GREEN
    const errCountGreen0 = results.consoleErrors.length + results.uncaughtExceptions.length;
    const greenState = await evaluate(`
      (function() {
        cycleCrtMode();
        const btn = document.getElementById('crt-toggle-btn');
        return {
          currentMode: currentCrtMode,
          bodyHasGreen: document.body.classList.contains('crt-mode-green'),
          bodyHasAmber: document.body.classList.contains('crt-mode-amber'),
          btnText: btn ? btn.textContent.trim() : ''
        };
      })()
    `);
    await captureScreenshot('crt_mode_green.png');
    const errCountGreen1 = results.consoleErrors.length + results.uncaughtExceptions.length;
    const greenPassed = greenState.currentMode === 'green' &&
                        greenState.bodyHasGreen &&
                        !greenState.bodyHasAmber &&
                        greenState.btnText.includes('P31 GREEN') &&
                        (errCountGreen1 === errCountGreen0);
    results.crtToggles['green'] = { ...greenState, passed: greenPassed };
    if (!greenPassed) results.allPassed = false;
    console.log(`  [CRT P31 GREEN] passed=${greenPassed} mode=${greenState.currentMode} btnText="${greenState.btnText}"`);

    // Step 2: Cycle to P3 AMBER
    const errCountAmber0 = results.consoleErrors.length + results.uncaughtExceptions.length;
    const amberState = await evaluate(`
      (function() {
        cycleCrtMode();
        const btn = document.getElementById('crt-toggle-btn');
        return {
          currentMode: currentCrtMode,
          bodyHasGreen: document.body.classList.contains('crt-mode-green'),
          bodyHasAmber: document.body.classList.contains('crt-mode-amber'),
          btnText: btn ? btn.textContent.trim() : ''
        };
      })()
    `);
    await captureScreenshot('crt_mode_amber.png');
    const errCountAmber1 = results.consoleErrors.length + results.uncaughtExceptions.length;
    const amberPassed = amberState.currentMode === 'amber' &&
                        amberState.bodyHasAmber &&
                        !amberState.bodyHasGreen &&
                        amberState.btnText.includes('P3 AMBER') &&
                        (errCountAmber1 === errCountAmber0);
    results.crtToggles['amber'] = { ...amberState, passed: amberPassed };
    if (!amberPassed) results.allPassed = false;
    console.log(`  [CRT P3 AMBER] passed=${amberPassed} mode=${amberState.currentMode} btnText="${amberState.btnText}"`);

    // Step 3: Cycle to OFF
    const errCountOff0 = results.consoleErrors.length + results.uncaughtExceptions.length;
    const offState = await evaluate(`
      (function() {
        cycleCrtMode();
        const btn = document.getElementById('crt-toggle-btn');
        return {
          currentMode: currentCrtMode,
          bodyHasGreen: document.body.classList.contains('crt-mode-green'),
          bodyHasAmber: document.body.classList.contains('crt-mode-amber'),
          btnText: btn ? btn.textContent.trim() : ''
        };
      })()
    `);
    await captureScreenshot('crt_mode_off.png');
    const errCountOff1 = results.consoleErrors.length + results.uncaughtExceptions.length;
    const offPassed = offState.currentMode === 'off' &&
                      !offState.bodyHasGreen &&
                      !offState.bodyHasAmber &&
                      offState.btnText.includes('OFF') &&
                      (errCountOff1 === errCountOff0);
    results.crtToggles['off'] = { ...offState, passed: offPassed };
    if (!offPassed) results.allPassed = false;
    console.log(`  [CRT OFF] passed=${offPassed} mode=${offState.currentMode} btnText="${offState.btnText}"`);

    // =========================================================================
    // 4. SFX Toggles Verification
    // =========================================================================
    console.log('\n--- 4. Tactile SFX Audio Toggles Verification ---');

    await evaluate(`
      sfxEnabled = true;
      if (window.tactileAudio) window.tactileAudio.enabled = true;
      const btn = document.getElementById('sfx-toggle-btn');
      if (btn) btn.textContent = '🔊 SFX: ON';
    `);

    // Step 1: Toggle to OFF
    const errSfx0 = results.consoleErrors.length + results.uncaughtExceptions.length;
    const sfxOff = await evaluate(`
      (function() {
        toggleSfx();
        const btn = document.getElementById('sfx-toggle-btn');
        return {
          sfxEnabled: sfxEnabled,
          audioInstanceEnabled: window.tactileAudio ? window.tactileAudio.enabled : null,
          btnText: btn ? btn.textContent.trim() : ''
        };
      })()
    `);
    const errSfx1 = results.consoleErrors.length + results.uncaughtExceptions.length;
    const sfxOffPassed = sfxOff.sfxEnabled === false &&
                         sfxOff.btnText.includes('OFF') &&
                         (errSfx1 === errSfx0);
    results.sfxToggles['toggle_off'] = { ...sfxOff, passed: sfxOffPassed };
    if (!sfxOffPassed) results.allPassed = false;
    console.log(`  [SFX TOGGLE OFF] passed=${sfxOffPassed} sfxEnabled=${sfxOff.sfxEnabled} btnText="${sfxOff.btnText}"`);

    // Step 2: Toggle back to ON
    const errSfx2 = results.consoleErrors.length + results.uncaughtExceptions.length;
    const sfxOn = await evaluate(`
      (function() {
        toggleSfx();
        const btn = document.getElementById('sfx-toggle-btn');
        return {
          sfxEnabled: sfxEnabled,
          audioInstanceEnabled: window.tactileAudio ? window.tactileAudio.enabled : null,
          btnText: btn ? btn.textContent.trim() : ''
        };
      })()
    `);
    const errSfx3 = results.consoleErrors.length + results.uncaughtExceptions.length;
    const sfxOnPassed = sfxOn.sfxEnabled === true &&
                        sfxOn.btnText.includes('ON') &&
                        (errSfx3 === errSfx2);
    results.sfxToggles['toggle_on'] = { ...sfxOn, passed: sfxOnPassed };
    if (!sfxOnPassed) results.allPassed = false;
    console.log(`  [SFX TOGGLE ON] passed=${sfxOnPassed} sfxEnabled=${sfxOn.sfxEnabled} btnText="${sfxOn.btnText}"`);

    // =========================================================================
    // 5. Kids Book Mesh Academy Walkthrough Verification
    // =========================================================================
    console.log('\n--- 5. Kids Book Mesh Academy Walkthrough Verification ---');
    const errAcad0 = results.consoleErrors.length + results.uncaughtExceptions.length;
    
    // Open Chapter 0 (Golden Passport)
    const acadState0 = await evaluate(`
      (function() {
        openAcademyCourse(0);
        const modal = document.getElementById('academy-modal');
        const title = document.getElementById('academy-chapter-title');
        const badge = document.getElementById('academy-chapter-badge');
        const stars = document.querySelectorAll('.chapter-star-dot');
        const normalView = document.getElementById('academy-normal-view');
        const zoomView = document.getElementById('academy-zoom-view');
        return {
          modalVisible: modal ? modal.style.display === 'flex' : false,
          titleText: title ? title.textContent.trim() : '',
          badgeText: badge ? badge.textContent.trim() : '',
          starCount: stars.length,
          hasNormal: normalView ? normalView.innerHTML.length > 50 : false,
          hasZoom: zoomView ? zoomView.innerHTML.length > 50 : false
        };
      })()
    `);

    // Jump to Chapter 5 (ZothDrive & ZothChat)
    const acadState5 = await evaluate(`
      (function() {
        openAcademyCourse(5);
        const title = document.getElementById('academy-chapter-title');
        const badge = document.getElementById('academy-chapter-badge');
        return {
          titleText: title ? title.textContent.trim() : '',
          badgeText: badge ? badge.textContent.trim() : ''
        };
      })()
    `);

    // Jump to Chapter 6 (ZothSearch & Network Inspector)
    const acadState6 = await evaluate(`
      (function() {
        openAcademyCourse(6);
        const title = document.getElementById('academy-chapter-title');
        const badge = document.getElementById('academy-chapter-badge');
        return {
          titleText: title ? title.textContent.trim() : '',
          badgeText: badge ? badge.textContent.trim() : ''
        };
      })()
    `);

    // Jump to Chapter 8 (ZNS Sovereign Names & CAS Block Swarm)
    const acadState8 = await evaluate(`
      (function() {
        openAcademyCourse(8);
        const title = document.getElementById('academy-chapter-title');
        const badge = document.getElementById('academy-chapter-badge');
        return {
          titleText: title ? title.textContent.trim() : '',
          badgeText: badge ? badge.textContent.trim() : ''
        };
      })()
    `);

    // Jump to Chapter 9 (Circuit & Amnesic History)
    const acadState9 = await evaluate(`
      (function() {
        openAcademyCourse(9);
        const title = document.getElementById('academy-chapter-title');
        const badge = document.getElementById('academy-chapter-badge');
        return {
          titleText: title ? title.textContent.trim() : '',
          badgeText: badge ? badge.textContent.trim() : ''
        };
      })()
    `);

    // Jump to Chapter 10 (CAS Swarm Transfers & Shortcuts)
    const acadState10 = await evaluate(`
      (function() {
        openAcademyCourse(10);
        const title = document.getElementById('academy-chapter-title');
        const badge = document.getElementById('academy-chapter-badge');
        return {
          titleText: title ? title.textContent.trim() : '',
          badgeText: badge ? badge.textContent.trim() : ''
        };
      })()
    `);

    // Close modal
    const acadClosed = await evaluate(`
      (function() {
        closeAcademyCourse();
        const modal = document.getElementById('academy-modal');
        return modal ? modal.style.display === 'none' : false;
      })()
    `);

    const errAcad1 = results.consoleErrors.length + results.uncaughtExceptions.length;
    const acadPassed = acadState0.modalVisible &&
                       acadState0.starCount === 12 &&
                       acadState0.hasNormal &&
                       acadState0.hasZoom &&
                       acadState5.badgeText.includes('CHAPTER 6') &&
                       acadState6.badgeText.includes('CHAPTER 7') &&
                       acadState8.badgeText.includes('CHAPTER 9') &&
                       acadState9.badgeText.includes('CHAPTER 10') &&
                       acadState10.badgeText.includes('CHAPTER 11') &&
                       acadClosed &&
                       (errAcad1 === errAcad0);

    results.academyVerification = {
      chapter0: acadState0,
      chapter5: acadState5,
      chapter6: acadState6,
      chapter8: acadState8,
      chapter9: acadState9,
      chapter10: acadState10,
      closed: acadClosed,
      passed: acadPassed
    };
    if (!acadPassed) results.allPassed = false;
    console.log(`  [ACADEMY 12-CHAPTER WALKTHROUGH] passed=${acadPassed} stars=${acadState0.starCount} closed=${acadClosed} newErrors=${errAcad1 - errAcad0}`);

    // =========================================================================
    // 6. Dynamic Browser Tab Management & Keyboard Navigation Verification
    // =========================================================================
    console.log('\n--- 6. Dynamic Tab Management & Keyboard Shortcuts Verification ---');
    const tabState0 = await evaluate(`
      (function() {
        const initialTabs = document.querySelectorAll('.browser-tab').length;
        // 1. Navigate to uncached route: zoth://zoth-drive
        navigateTo('zoth://zoth-drive');
        const driveTab = document.querySelector('.browser-tab[data-url="zoth://zoth-drive"]');
        const hasDriveTab = !!driveTab;

        // 2. Navigate to another route: zoth://names
        navigateTo('zoth://names');
        const namesTab = document.querySelector('.browser-tab[data-url="zoth://names"]');
        const hasNamesTab = !!namesTab;

        // 3. Close the names tab
        closeTab('zoth://names');
        const namesTabAfterClose = document.querySelector('.browser-tab[data-url="zoth://names"]');
        const isClosed = !namesTabAfterClose;

        // 4. Test keyboard shortcuts dispatch (Escape key and Ctrl+L)
        document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
        document.dispatchEvent(new KeyboardEvent('keydown', { key: 'l', ctrlKey: true }));

        return {
          initialTabs,
          hasDriveTab,
          hasNamesTab,
          isClosed,
          currentActiveUrl: navHistory[historyIndex]
        };
      })()
    `);

    const tabsPassed = tabState0.hasDriveTab && tabState0.hasNamesTab && tabState0.isClosed;
    results.dynamicTabVerification = { ...tabState0, passed: tabsPassed };
    if (!tabsPassed) results.allPassed = false;
    console.log(`  [DYNAMIC TABS] passed=${tabsPassed} driveTabAdded=${tabState0.hasDriveTab} namesTabAdded=${tabState0.hasNamesTab} tabClosed=${tabState0.isClosed}`);

    // =========================================================================
    // 7. Sphinx Mixnet Circuit, History, and Transfers Modals Verification
    // =========================================================================
    console.log('\n--- 7. Sphinx Circuit, History, and Transfers Modals Verification ---');
    const modalVerification = await evaluate(`
      (async function() {
        // 1. Circuit Modal
        await openCircuitModal();
        const circuitModal = document.getElementById('circuit-modal');
        const circuitVisible = circuitModal && circuitModal.style.display === 'flex';
        const circuitHasHops = document.getElementById('circuit-hops-container').textContent.includes('HOP');
        closeCircuitModal();
        const circuitClosed = circuitModal && circuitModal.style.display === 'none';

        // 2. History Modal
        openHistoryModal();
        const historyModal = document.getElementById('history-modal');
        const historyVisible = historyModal && historyModal.style.display === 'flex';
        const historyHasItems = document.getElementById('history-items-list').children.length > 0;
        closeHistoryModal();
        const historyClosed = historyModal && historyModal.style.display === 'none';

        // 3. Transfers Modal
        await openTransfersModal();
        const transfersModal = document.getElementById('transfers-modal');
        const transfersVisible = transfersModal && transfersModal.style.display === 'flex';
        closeTransfersModal();
        const transfersClosed = transfersModal && transfersModal.style.display === 'none';

        // 4. Omnibar Autocomplete
        const omniInput = document.getElementById('omnibar-input');
        omniInput.value = 'radio';
        handleOmnibarInput({ target: omniInput });
        const suggestionsBox = document.getElementById('omnibar-suggestions');
        const suggestionsVisible = suggestionsBox && suggestionsBox.style.display === 'flex';
        const suggestionsCount = suggestionsBox ? suggestionsBox.children.length : 0;
        closeOmnibarSuggestions();
        const suggestionsClosed = suggestionsBox && suggestionsBox.style.display === 'none';

        return {
          circuitVisible,
          circuitHasHops,
          circuitClosed,
          historyVisible,
          historyHasItems,
          historyClosed,
          transfersVisible,
          transfersClosed,
          suggestionsVisible,
          suggestionsCount,
          suggestionsClosed
        };
      })()
    `);

    const modalsPassed = modalVerification.circuitVisible &&
                         modalVerification.circuitClosed &&
                         modalVerification.historyVisible &&
                         modalVerification.historyClosed &&
                         modalVerification.transfersVisible &&
                         modalVerification.transfersClosed &&
                         modalVerification.suggestionsVisible &&
                         modalVerification.suggestionsCount > 0 &&
                         modalVerification.suggestionsClosed;

    results.modalVerification = { ...modalVerification, passed: modalsPassed };
    if (!modalsPassed) results.allPassed = false;
    console.log(`  [SOVEREIGN MODALS & AUTOCOMPLETE] passed=${modalsPassed} circuit=${modalVerification.circuitVisible} history=${modalVerification.historyVisible} transfers=${modalVerification.transfersVisible} autocompleteItems=${modalVerification.suggestionsCount}`);

    // =========================================================================
    // Final Summary
    // =========================================================================
    console.log('\n--- 8. Verification Results Summary ---');
    console.log(`Total Console Errors: ${results.consoleErrors.length}`);
    console.log(`Total Uncaught Exceptions: ${results.uncaughtExceptions.length}`);
    console.log(`Screenshots Captured: ${results.screenshots.length}`);
    console.log(`Overall Verification Passed: ${results.allPassed ? '✅ YES (PASS)' : '❌ NO (FAIL)'}`);

    const reportPath = process.env.VERIFY_REPORT_PATH
      ? path.resolve(process.env.VERIFY_REPORT_PATH)
      : path.join(REPO_ROOT, 'verification_report.json');
    fs.writeFileSync(reportPath, JSON.stringify(results, null, 2), 'utf-8');
    console.log(`Report written to ${reportPath}`);

  } catch (err) {
    console.error('[FATAL ERROR]', err);
    results.allPassed = false;
    results.fatalError = err.message;
  } finally {
    cleanup();
    process.exit(results.allPassed ? 0 : 1);
  }
}

run();
