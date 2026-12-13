import re
import subprocess
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parent.parent
TEMPLATES_DIR = ROOT / "pkg" / "apps" / "templates"
STRIPE_COFFEE_URL = "https://buy.stripe.com/3cIfZg27PdKo2D64Ocfw40X"
SOLANA_TIP_ADDR = "GG2eQbVh8ut1BK6j1A2tz7pSySdLpD38BgyEhGcxdXoK"


def test_go_mod_declares_zothnet_module():
    go_mod = (ROOT / "go.mod").read_text(encoding="utf-8")
    assert "module github.com/1nc0gn30/zothnet" in go_mod


def test_go_test_suite_passes():
    result = subprocess.run(
        ["go", "test", "./..."],
        cwd=ROOT,
        capture_output=True,
        text=True,
        timeout=60,
    )
    assert result.returncode == 0, f"go test failed:\n{result.stdout}\n{result.stderr}"


def test_zothnet_cli_help_exits_zero():
    cli_bin = ROOT / "bin" / "zothnet"
    assert cli_bin.exists(), "Missing compiled bin/zothnet binary"
    result = subprocess.run(
        [str(cli_bin), "--help"],
        cwd=ROOT,
        capture_output=True,
        text=True,
        timeout=15,
    )
    assert result.returncode == 0, f"zothnet --help failed: {result.stderr}"
    combined = result.stdout + result.stderr
    assert "Usage:" in combined
    assert "zothnet" in combined.lower()


@pytest.mark.parametrize("template_name", ["zoth_drive.html", "zoth_radio.html"])
def test_web_template_guardrails(template_name: str):
    path = TEMPLATES_DIR / template_name
    assert path.exists(), f"Missing template {template_name}"
    html = path.read_text(encoding="utf-8")
    assert len(html) > 1000, f"Template {template_name} unexpectedly small"

    # Mobile viewport meta
    assert re.search(
        r'<meta\s+name="viewport"\s+content="width=device-width,\s*initial-scale=1\.0"',
        html,
        re.IGNORECASE,
    ), f"{template_name} missing viewport meta tag"

    # Balanced HTML structural tags
    for tag in ("html", "head", "body", "style", "script"):
        opens = len(re.findall(rf"<{tag}(?:\s|>)", html, re.IGNORECASE))
        closes = len(re.findall(rf"</{tag}>", html, re.IGNORECASE))
        assert opens == closes, f"{template_name} has unbalanced <{tag}>: {opens} vs {closes}"

    # Open-access support options
    assert STRIPE_COFFEE_URL in html, f"{template_name} missing Stripe Buy Us a Coffee URL"
    assert SOLANA_TIP_ADDR in html, f"{template_name} missing Solana tip address"

    # Zero paywalls / DePay stubs
    lower = html.lower()
    for forbidden in ("depay", "free citizen tier", "paywall-blur", "license-modal"):
        assert forbidden not in lower, f"{template_name} contains forbidden token: {forbidden}"


def test_dashboard_zero_inline_handlers_with_delegation():
    html = (ROOT / "pkg" / "web" / "dashboard.html").read_text(encoding="utf-8")
    assert not re.search(r"<[a-zA-Z][^>]*\sonclick\s*=", html), "dashboard must not use inline handlers"
    assert "addEventListener('click'" in html
    assert html.count("data-action=") >= 150, "delegation coverage regressed"
    for action in ("navigateTo", "press", "insertAsset", "closeTab",
                   "copy-sol", "openPairModal"):
        assert f'data-action="{action}"' in html, f"missing data-action {action}"
    # Every data-action must resolve: global fn or explicit special-case.
    specials = {"external", "copy-sol", "settle-alert", "closeTransfersModal"}
    actions = set(re.findall(r'data-action="([a-zA-Z]+)"', html))
    for action in actions - specials:
        assert re.search(rf"function {action}\s*\(", html), f"data-action {action} has no function"


def test_server_binds_loopback_by_default():
    src = (ROOT / "pkg" / "web" / "server.go").read_text(encoding="utf-8")
    assert 'listenAddr = "127.0.0.1:9900"' in src
    assert 'Access-Control-Allow-Origin", "*"' not in src
    assert "frame-ancestors 'self'" in src


def test_radar_deeplink_button_delegated():
    html = (ROOT / "pkg" / "web" / "dashboard.html").read_text(encoding="utf-8")
    assert 'data-action="copyRadarLink"' in html
    assert 'id="radar-mode-link"' in html
    assert 'title="Copy shareable radar mode link (?radar=)"' in html
    # Delegation resolves via window[action]: global fn must exist.
    assert re.search(r"function copyRadarLink\s*\(", html)
    assert "addEventListener('click'" in html


def test_radar_oneshot_applier_allowlisted():
    html = (ROOT / "pkg" / "web" / "dashboard.html").read_text(encoding="utf-8")
    assert "function applyRadarFromURL()" in html
    assert "function buildRadarLink()" in html
    assert "__radarConsumed" in html
    assert "applyRadarFromURL();" in html
    assert "RADAR_MODES = ['sweep', 'braille', 'fft']" in html
    assert "RADAR_MODES.indexOf(mode)" in html
    for mode in ("sweep", "braille", "fft"):
        assert f'data-arg="{mode}"' in html, f"missing radar mode {mode}"
        assert f'id="radar-mode-{mode}"' in html, f"missing radar button {mode}"


def test_onion_command_panel_controls_delegated():
    html = (ROOT / "pkg" / "web" / "dashboard.html").read_text(encoding="utf-8")
    for action in (
        "triggerNewIdentity",
        "setCircuitHopMode",
        "setSecurityShield",
        "setCircuitTransport",
        "setCircuitChaff",
        "isolateStreamDomain",
    ):
        assert f'data-action="{action}"' in html, f"missing onion data-action {action}"
        assert re.search(rf"function {action}\s*\(", html), f"missing global fn {action}"
    assert "function applyIframeSecurityShield(" in html


def test_systemd_unit_binds_loopback_without_hardware_alias():
    unit = (ROOT / "systemd" / "zothnet.service").read_text(encoding="utf-8")
    assert "--web 127.0.0.1:9900" in unit
    assert "0.0.0.0:9900" not in unit
    assert "Laptop" not in unit
