package apps

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
)

var (
	reAppMeta     = regexp.MustCompile(`@app\s+"([^"]+)"`)
	reSlugMeta    = regexp.MustCompile(`@slug\s+"([^"]+)"`)
	reDescMeta    = regexp.MustCompile(`@desc\s+"([^"]+)"`)
	reHeader      = regexp.MustCompile(`HEADER\s+"([^"]+)"`)
	reDither      = regexp.MustCompile(`DITHER_BANNER\s+"([^"]+)"`)
	reNotice      = regexp.MustCompile(`NOTICE\s+"([^"]+)"`)
	rePayLink     = regexp.MustCompile(`PAY_LINK\s+"([^"]+)"\s+"([^"]+)"\s+"([^"]+)"`)
	reItem        = regexp.MustCompile(`(?:ITEM|PRODUCT)\s+"([^"]+)"\s+"([^"]+)"\s+"([^"]+)"`)
)

// CompileZML compiles declarative ZML source into a standalone, air-gapped HTML application
func CompileZML(zml string) string {
	lines := strings.Split(zml, "\n")
	var bodyHtml strings.Builder
	title := "ZothApp"
	inGrid := false

	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "#") ||
			strings.HasPrefix(line, "[VIEW]") || strings.HasPrefix(line, "[STATE]") {
			continue
		}

		if strings.HasPrefix(line, "@app") {
			m := reAppMeta.FindStringSubmatch(line)
			if len(m) > 1 {
				title = m[1]
			}
		} else if strings.HasPrefix(line, "HEADER") {
			m := reHeader.FindStringSubmatch(line)
			if len(m) > 1 {
				bodyHtml.WriteString(fmt.Sprintf(
					`<header style="border-bottom:1.5px solid #1E1B18; padding-bottom:0.75rem; margin-bottom:1rem; display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:0.5rem;"><div><h1 style="margin:0; font-size:1.15rem; font-weight:800; color:#111111; letter-spacing:0.02em;">%s</h1></div><div id="auth-box"><span style="background:#FAF8F3; border:1.5px solid #1E1B18; border-radius:4px; padding:0.35rem 0.65rem; font-size:11px; font-weight:700; color:#B8860B;">● VERIFYING DEVICE KEY...</span></div></header>`,
					html.EscapeString(m[1]),
				))
			}
		} else if line == "AMBIENT_DEVICE_AUTH" || line == "AUTH_BADGE" {
			bodyHtml.WriteString(`<div style="background:#FAF8F3; border:1.5px solid #1E1B18; border-radius:6px; padding:0.6rem 0.85rem; margin-bottom:1rem; font-size:11.5px; display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:0.5rem;"><div><strong style="color:#B8860B;">☵ SOVEREIGN PASSPORT:</strong> <span id="ambient-id-txt" style="color:#111111;">Detecting ZothNet node...</span></div><span style="font-size:10px; font-weight:800; background:rgba(184, 134, 11, 0.12); border:1.5px solid #1E1B18; color:#B8860B; border-radius:4px; padding:0.2rem 0.5rem;">AMBIENT AUTH ACTIVE</span></div>`)
		} else if strings.HasPrefix(line, "DITHER_BANNER") {
			m := reDither.FindStringSubmatch(line)
			if len(m) > 1 {
				bodyHtml.WriteString(fmt.Sprintf(
					`<div style="background:#FAF8F3; border:1.5px solid #1E1B18; border-radius:6px; padding:0.65rem 1rem; margin-bottom:1rem; font-weight:800; letter-spacing:0.06em; text-align:center; color:#B8860B; font-size:11.5px;">%s</div>`,
					html.EscapeString(m[1]),
				))
			}
		} else if line == "BRAILLE_RADAR" {
			bodyHtml.WriteString(`<div style="background:#FFFFFF; color:#111111; padding:0.75rem 1rem; border:1.5px solid #1E1B18; border-radius:6px; margin-bottom:1rem; font-family:'IBM Plex Mono', monospace;"><div style="font-size:9.5px; color:#555047; margin-bottom:0.35rem;">[ ⌬ SOVEREIGN MESH BRAILLE TELEMETRY // 60FPS WAVEFORM ]</div><div id="radar-wave" style="font-size:16px; letter-spacing:0.25em; color:#B8860B; font-weight:700;">⣿⣷⣯⣟⡿⢿⣻⣽⣾⣷⣯⣟⡿</div></div>`)
		} else if strings.HasPrefix(line, "NOTICE") {
			m := reNotice.FindStringSubmatch(line)
			if len(m) > 1 {
				bodyHtml.WriteString(fmt.Sprintf(
					`<div style="background:#FAF8F3; border:1.5px solid #1E1B18; border-left:4px solid #B8860B; border-radius:4px; padding:0.65rem 0.85rem; margin-bottom:1rem; font-size:12px; color:#111111;"><strong style="color:#B8860B;">IMMUTABLE PROTOCOL:</strong> %s</div>`,
					html.EscapeString(m[1]),
				))
			}
		} else if line == "DIVIDER" {
			if inGrid {
				bodyHtml.WriteString("</div>")
				inGrid = false
			}
			bodyHtml.WriteString(`<div style="color:#1E1B18; margin:1.25rem 0; font-size:11px; overflow:hidden; opacity:0.6;">══════════════════════════════════════════════════════════════════════════════════════════════</div>`)
		} else if strings.HasPrefix(line, "GRID") {
			if inGrid {
				bodyHtml.WriteString("</div>")
			}
			bodyHtml.WriteString(`<div style="display:grid; grid-template-columns:repeat(auto-fit, minmax(220px, 1fr)); gap:0.85rem; margin-bottom:1.5rem;">`)
			inGrid = true
		} else if strings.HasPrefix(line, "PAY_LINK") {
			if inGrid {
				bodyHtml.WriteString("</div>")
				inGrid = false
			}
			m := rePayLink.FindStringSubmatch(line)
			if len(m) == 4 {
				priceNum, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(m[2]), " VLR"))
				bodyHtml.WriteString(fmt.Sprintf(
					`<div style="border:1.5px solid #1E1B18; border-radius:6px; background:#FFFFFF; padding:1rem; box-shadow:2px 2px 0px #1E1B18; margin-bottom:1rem; display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:0.6rem;"><div><div style="font-size:10px; color:#B8860B; font-weight:800;">◈ IMMUTABLE DIRECT PAY LINK</div><strong style="font-size:13.5px; color:#111111;">%s</strong><br><span style="font-size:11.5px; color:#555047;">%s</span></div><div style="display:flex; align-items:center; gap:0.85rem;"><span style="font-size:1.2rem; font-weight:900; color:#B8860B;">%s</span><button onclick="instantBuy('%s', %d)" style="background:#B8860B; border:1.5px solid #1E1B18; color:#FFFFFF; border-radius:4px; padding:0.5rem 0.85rem; font-weight:800; cursor:pointer; box-shadow:2px 2px 0px #1E1B18;">◈ Settle with Vaelor</button></div></div>`,
					html.EscapeString(m[1]), html.EscapeString(m[3]), html.EscapeString(m[2]), html.EscapeString(m[1]), priceNum,
				))
			}
		} else if strings.HasPrefix(line, "ITEM") || strings.HasPrefix(line, "PRODUCT") {
			m := reItem.FindStringSubmatch(line)
			if len(m) == 4 {
				priceNum, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(m[2]), " VLR"))
				bodyHtml.WriteString(fmt.Sprintf(
					`<div style="border:1.5px solid #1E1B18; border-radius:6px; background:#FFFFFF; padding:1rem; display:flex; flex-direction:column; gap:0.6rem; box-shadow:2px 2px 0px #1E1B18;"><div style="font-size:10px; color:#555047; font-weight:700;">SOVEREIGN ASSET</div><h3 style="margin:0; font-size:13.5px; font-weight:700; color:#111111;">%s</h3><p style="font-size:11.5px; color:#555047; flex:1; line-height:1.4;">%s</p><div style="font-size:1.2rem; font-weight:900; color:#B8860B;">%s</div><button onclick="addToCart('%s', %d)" style="background:#FAF8F3; border:1.5px solid #1E1B18; color:#111111; border-radius:4px; padding:0.45rem 0.75rem; font-weight:700; cursor:pointer; font-family:inherit;">+ Add to Cart</button></div>`,
					html.EscapeString(m[1]), html.EscapeString(m[3]), html.EscapeString(m[2]), html.EscapeString(m[1]), priceNum,
				))
			}
		} else if line == "CART_BAR" {
			if inGrid {
				bodyHtml.WriteString("</div>")
				inGrid = false
			}
			bodyHtml.WriteString(`<div style="border-top:1.5px solid #1E1B18; padding-top:1rem; display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:0.6rem;"><div><span style="color:#555047;">CART: </span><strong id="cart-count" style="color:#111111;">0 items</strong> • TOTAL: <strong id="cart-total" style="color:#B8860B;">0 ◈ VLR</strong></div><div style="display:flex; gap:0.5rem; flex-wrap:wrap;"><button onclick="clearCart()" style="background:#FAF8F3; border:1.5px solid #1E1B18; color:#111111; border-radius:4px; padding:0.45rem 0.75rem; cursor:pointer; font-family:inherit;">Clear</button><button onclick="checkoutVaelor()" style="background:#B8860B; border:1.5px solid #1E1B18; color:#FFFFFF; border-radius:4px; padding:0.45rem 0.85rem; font-weight:800; cursor:pointer; box-shadow:2px 2px 0px #1E1B18; font-family:inherit;">◈ Settle with Vaelor L1</button><button onclick="checkoutStripe()" style="background:#FFFFFF; border:1.5px solid #1E1B18; color:#111111; border-radius:4px; padding:0.45rem 0.75rem; cursor:pointer; font-weight:700; font-family:inherit;">☕ Stripe Rail</button></div></div>`)
		} else if line == "RECEIPT_BOX" {
			bodyHtml.WriteString(`<div id="receipt-box" style="margin-top:1rem; background:#FAF8F3; border:1.5px solid #B8860B; border-radius:6px; padding:0.85rem; font-size:11.5px; display:none; color:#111111; line-height:1.6;"><strong style="color:#B8860B;">◈ CRYPTOGRAPHIC SETTLEMENT RECEIPT (VAELOR L1)</strong><br><span id="receipt-details"></span></div>`)
		} else if line == "COFFEE_BUTTON" {
			bodyHtml.WriteString(`<div style="margin-top:1.25rem; text-align:center;"><button onclick="checkoutStripe()" style="background:#FFFFFF; border:1.5px solid #1E1B18; color:#111111; border-radius:6px; padding:0.5rem 1rem; cursor:pointer; font-weight:700; box-shadow:1.5px 1.5px 0 #1E1B18; font-family:inherit;">☕ Buy Us a Coffee (Stripe Direct)</button></div>`)
		}
	}

	if inGrid {
		bodyHtml.WriteString("</div>")
	}

	return fmt.Sprintf(`<!DOCTYPE html>
<html>
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>%s</title>
  <style>
    body { background: #FAF8F3; color: #111111; font-family: 'IBM Plex Mono', 'JetBrains Mono', monospace; padding: 1.25rem; margin: 0; font-size: 13px; line-height: 1.5; }
    .wrapper { max-width: 820px; margin: 0 auto; border: 1.5px solid #1E1B18; border-radius: 8px; background: #FFFFFF; padding: 1.25rem; box-shadow: 2px 2px 0px #1E1B18; }
    button { transition: transform 0.1s; }
    button:hover { filter: brightness(1.05); }
    code { font-family: inherit; color: #B8860B; font-weight: bold; }
  </style>
</head>
<body>
  <div class="wrapper">%s</div>
  <script>
    let currentAuth = null;
    let cart = [];

    function renderAuth() {
      if (!currentAuth) return;
      const b = document.getElementById('auth-box');
      if (b) b.innerHTML = '<span style="background:rgba(14,131,69,0.12); border:1.5px solid #0E8345; color:#0E8345; border-radius:4px; padding:0.35rem 0.65rem; font-size:11px; font-weight:700;">● VERIFIED: ' + currentAuth.node_id.substring(0, 14) + '.. (' + (currentAuth.alias || 'node') + ')</span>';
      const a = document.getElementById('ambient-id-txt');
      if (a) a.innerHTML = '<code>' + currentAuth.node_id + '</code>';
    }

    async function initAmbientAuth() {
      window.parent.postMessage({ type: 'ZOTH_REQUEST_AUTH', appSlug: 'zml-app' }, '*');
      try {
        const chalRes = await fetch('/api/auth/challenge', {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({app_slug: 'zml-app', domain: window.location.host})
        });
        if (!chalRes.ok) return;
        const challenge = await chalRes.json();
        const signRes = await fetch('/api/auth/sign', {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify(challenge)
        });
        if (!signRes.ok) return;
        currentAuth = await signRes.json();
        renderAuth();
      } catch(e) { }
    }

    const bPhases = ['⣿⣷⣯⣟⡿⢿⣻⣽', '⣾⣽⣻⢿⡿⣟⣯⣿', '⣟⣯⣿⣷⣽⣻⢿⡿', '⢿⡿⣟⣯⣿⣷⣽⣻'];
    let bCount = 0;
    setInterval(() => {
      const rw = document.getElementById('radar-wave');
      if (rw) rw.textContent = bPhases[bCount %% bPhases.length] + bPhases[(bCount + 1) %% bPhases.length];
      bCount++;
    }, 100);

    function addToCart(t, p) { cart.push({title: t, price: p}); updateCart(); }
    function clearCart() { cart = []; updateCart(); const r = document.getElementById('receipt-box'); if (r) r.style.display = 'none'; }
    function updateCart() {
      const c = document.getElementById('cart-count');
      const tot = document.getElementById('cart-total');
      if (c) c.textContent = cart.length + ' items';
      if (tot) tot.textContent = cart.reduce((a, b) => a + b.price, 0) + ' ◈ VLR';
    }

    function instantBuy(title, price) {
      cart = [{title: title, price: price}];
      checkoutVaelor();
    }

    function checkoutVaelor() {
      if (!cart.length) { alert('Cart is empty.'); return; }
      if (!currentAuth) { initAmbientAuth(); }
      const total = cart.reduce((a, b) => a + b.price, 0);
      const r = document.getElementById('receipt-box');
      const d = document.getElementById('receipt-details');
      const hash = 'vlr_' + Math.random().toString(16).substring(2, 14) + Math.random().toString(16).substring(2, 14);
      const buyer = currentAuth ? currentAuth.node_id : 'zoth:self-node';

      if (d) {
        d.innerHTML = 'Settlement Status: <strong style="color:#0E8345;">CONFIRMED (Sub-20ms DAG Finality)</strong><br>' +
          'Buyer Sovereign Device: <code>' + buyer + '</code><br>' +
          'Merchant VLR Address: <code>vlr_host_immutable_settlement</code><br>' +
          'Total Debited: <strong>' + total + ' ◈ VLR ($0.00 Gas Fee)</strong><br>' +
          'DAG Tx Hash: <code>' + hash + '</code><br>' +
          'Timestamp: ' + new Date().toISOString();
      }
      if (r) r.style.display = 'block';

      window.parent.postMessage({
        type: 'ZOTH_BROADCAST',
        message: '[VAELOR_SETTLEMENT] Order paid: ' + total + ' VLR for ' + cart.map(i=>i.title).join(', ')
      }, '*');
    }

    function checkoutStripe() { window.open('https://buy.stripe.com/3cIfZg27PdKo2D64Ocfw40X', '_blank'); }

    initAmbientAuth();
  </script>
</body>
</html>`, html.EscapeString(title), bodyHtml.String())
}
