"""Exercise the node directory on two signed-in devices and in the offline simulator."""
from copy import deepcopy
from pathlib import Path

from playwright.sync_api import expect

from live_browser import fixtures


def roster():
    # Keep several nodes of each coin, including one with no known origin.
    samples = fixtures()[:2]
    rows = []
    for i in range(24):
        row = deepcopy(samples[i % 2])
        row["id"] = row["snapshot"]["node_id"] = f"{i + 160:024x}"
        row["name"] = f"Monitor {i + 1:02d}"
        if i == 1:
            row["snapshot"]["origin"]["ipv4"]["location"]["country"] = "JP"
        if i == 3:
            row["snapshot"]["origin"]["ipv4"].pop("location")
        rows.append(row)
    return rows


def show(page, rows):
    page.wait_for_function("() => typeof window.deliver==='function'")
    page.evaluate("rows => window.deliver(rows)", rows)
    expect(page.locator(".cards .card")).to_have_count(len(rows))


def browse(page):
    page.locator("#browse-nodes").click()
    expect(page.locator("#node-search")).to_be_visible()
    assert page.locator("dialog:has(#node-picker)").evaluate("el=>el.scrollWidth<=el.clientWidth+1")


def row(page, identity):
    return page.locator(f'#node-picker .node-row[data-id="{identity}"]')


def edit(page, identity):
    item = row(page, identity)
    if not item.locator(".node-tint").is_visible():
        item.locator(".edit-node").click()
    return item


def check_overlapping_edits(desktop, mobile, first, second):
    # Hold the first save until the other browser has saved a different override
    # in the same nested settings map. Both devices must converge without reload.
    pending = []
    desktop.route("**/api/live/settings", lambda route: pending.append(route))
    try:
        with desktop.expect_request(lambda r: r.method == "PATCH"):
            edit(desktop, first).locator(".node-tint").fill("#33ccff")
        with mobile.expect_response(lambda r: r.request.method == "PATCH") as response:
            edit(mobile, second).locator(".node-tint").fill("#d82b67")
        assert response.value.ok
        with desktop.expect_response(lambda r: r.request.method == "PATCH") as response:
            pending[0].continue_()
        assert response.value.ok
    finally:
        desktop.unroute("**/api/live/settings")
    for page in (desktop, mobile):
        page.wait_for_function("""([a,b]) =>
          nodes.find(n=>n.id===a).color==='#33ccff' &&
          nodes.find(n=>n.id===b).color==='#d82b67'""", arg=[first, second])


def check_live_nodes(desktop, mobile):
    rows = roster()
    first, second = rows[0]["id"], rows[2]["id"]
    for page in (desktop, mobile):
        page.locator("#mode-switch").click()
        expect(page.locator("#demo")).to_have_text("Live")
        for size in (1, 2, len(rows)):
            show(page, rows[:size])
        assert page.locator("nav button").count() < 5
        browse(page)

    # Coin, origin and group search are independent of navigation on other screens.
    desktop.locator("#group-by").select_option("coin")
    expect(mobile.locator("#group-by")).to_have_value("coin")
    expect(mobile.locator(".cards .group-title")).to_have_count(2)
    desktop.locator(".group-visibility").first.click()
    expect(mobile.locator(".card.is-hidden")).to_have_count(len(rows) // 2)
    assert mobile.evaluate("active.length===12 && shown.every(p=>p.n.ticker==='XMR')")
    mobile.locator("#show-all").click()
    expect(desktop.locator(".card.is-hidden")).to_have_count(0)
    mobile.locator("#group-by").select_option("location")
    expect(desktop.locator(".cards .group-title")).to_have_count(3)
    search = mobile.locator("#node-search")
    matches = mobile.locator("#node-picker .node-row:visible")
    for query, count in (("xmr", 12), ("japan", 1), ("missing name", 0), ("monitor 23", 1)):
        search.fill(query)
        expect(matches).to_have_count(count)
    search.press("Enter")
    expect(mobile.locator("#identity h1")).to_have_text("Monitor 23")
    expect(mobile.locator("#node-picker")).to_be_hidden()
    mobile.locator("nav button").first.click()
    expect(mobile.locator(".card")).to_have_count(len(rows))
    browse(mobile)
    search.clear()
    desktop.locator("#group-by").select_option("custom")
    expect(mobile.locator("#group-by")).to_have_value("custom")
    check_overlapping_edits(desktop, mobile, first, second)

    field = edit(desktop, first).locator(".group-name")
    field.fill("Lab <A> & B")
    field.blur()
    expect(desktop.locator(".picker-heading").filter(has_text="Lab <A> & B")).to_have_count(1)
    expect(mobile.locator(".cards")).to_contain_text("Lab <A> & B")
    search.fill("lab")
    expect(matches).to_have_count(1)
    row(mobile, first).locator(".visibility").click()
    expect(row(desktop, first).locator(".visibility")).to_have_attribute("aria-pressed", "false")
    expect(desktop.locator(".card.is-hidden")).to_have_count(1)
    # A hidden node can still be monitored individually, including all its peers.
    row(mobile, first).locator(".node-jump").click()
    expect(mobile.locator("#identity h1")).to_have_text(rows[0]["name"])
    assert mobile.evaluate("id=>shown.length>0 && shown.every(p=>p.n.id===id)", first)
    mobile.locator("nav button").first.click()

    mobile.locator('.projection-switch [aria-label="Flat map"]').click()
    expect(desktop.locator("body.flat")).to_have_count(1)
    desktop.reload()
    show(desktop, list(reversed(rows)))  # Settings must follow each ID, even after reordering.
    for page in (desktop, mobile):
        expect(page.locator(".card.is-hidden")).to_have_count(1)
        assert page.evaluate("""id => shown.length>0 && shown.every(p=>p.n.id!==id)
          && !active.some(n=>n.id===id) && nodes.find(n=>n.id===id).color==='#33ccff'""", first)
        expect(page.locator(".cards")).to_contain_text("Lab <A> & B")
        # Hidden collectors still receive updates, without drawing a burst.
        assert page.evaluate("""row => {
            row.snapshot.peers.items[0].rx_bytes='100000'
            window.advance({replace:[row]})
            const node=nodes.find(n=>n.id===row.id)
            return node.connections.get('p0').rx==='100000' && !pulses.some(p=>p.p.n.id===row.id)
        }""", rows[0])
    browse(desktop)
    desktop.locator("#show-all").click()
    expect(mobile.locator(".card.is-hidden")).to_have_count(0)
    edit(desktop, first).locator(".reset-tint").click()
    mobile.wait_for_function("""([a,b])=>nodes.find(n=>n.id===a).color===coinPrefs[0].color &&
        nodes.find(n=>n.id===b).color==='#d82b67'""", arg=[first, second])
    desktop.locator("#close").click()
    for page in (desktop, mobile):
        page.locator("#mode-switch").click()
        expect(page.locator("#demo")).to_have_text("Simulation")
        expect(page.locator(".cards .group-title")).to_have_count(0)


def check_offline_nodes(browser):
    context = browser.new_context(viewport={"width": 390, "height": 844}, has_touch=True,
                                  is_mobile=True, device_scale_factor=3)
    page = context.new_page()
    page.goto(Path("frontend/index.html").resolve().as_uri())
    # A phone keeps its native resolution in both projections. Reusing the
    # same physical canvas across a resize or tab change must keep the camera
    # and marker coordinates in CSS pixels.
    assert page.evaluate("""() => canvas.width===canvas.clientWidth*3 &&
        canvas.height===canvas.clientHeight*3 && surfaceScale(360,300,4)===3 &&
        surfaceScale(1920,1080,3)**2*1920*1080<=3200001""")
    page.locator("nav button").nth(2).click()
    expect(page.locator("#origin-caption")).to_have_text("Amsterdam VPN")
    page.locator("#demo").click()
    for family in (0, 1):
        page.locator(f"#test-city-{family}").select_option("missing")
    expect(page.locator("#origin-caption")).to_have_text("Last known · Amsterdam")
    page.locator("#skip-wait").click()
    expect(page.locator("#origin-caption")).to_have_text("Fallback · London")
    page.locator("#test-reset").click()
    page.locator("#test-hide").click()
    page.locator('[aria-label="Flat map"]').click()
    expect(page.locator("#origin-caption")).to_be_empty()
    page.set_viewport_size({"width": 320, "height": 760})
    page.locator('[aria-label="Globe"]').click()
    expect(page.locator("#origin-caption")).to_have_text("Amsterdam VPN")
    page.wait_for_function("""() => globeLayer?.frame.width===canvas.clientWidth*3 &&
        globeLayer.frame.height===canvas.clientHeight*3 && hits.length>0""")
    assert page.evaluate("""() => document.body.scrollWidth<=320 &&
        globeLayer.frame.data.some((v,i)=>i%4===3 && v>80)""")
    page.set_viewport_size({"width": 390, "height": 844})
    page.locator("nav button").first.click()
    browse(page)
    page.locator("#group-by").select_option("coin")
    edit(page, "BTC").locator(".node-tint").fill("#dd00bb")
    row(page, "XMR").locator(".visibility").click()
    page.locator("#close").click()
    page.reload()
    expect(page.locator(".cards .group-title")).to_have_count(3)
    expect(page.locator(".card.is-hidden")).to_have_count(1)
    assert page.evaluate("""nodes[0].color==='#dd00bb' && active.length===2 &&
        shown.every(p=>p.n.ticker!=='XMR')""")
    browse(page)
    for coin in ("BTC", "XRP"):
        row(page, coin).locator(".visibility").click()
    assert page.evaluate("!active.length && !shown.length")
    page.locator("#show-all").click()
    assert page.evaluate("active.length===3 && shown.length>0")
    context.close()
