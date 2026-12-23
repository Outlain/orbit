"""Authenticated live-page checks with controlled server events and synthetic peers."""

import json
from pathlib import Path
from playwright.sync_api import expect


def fixtures():
    examples = json.loads(Path("shared/node-snapshot.schema.json").read_text())["examples"]
    rows = []
    for index, sample in enumerate(examples):
        sample["node_id"] = f"{index + 10:024x}"
        sample["origin"]["ipv4"].update(status="up", location={"country": "DE", "precision": "country"})
        if sample["peers"]["items"]:
            sample["peers"]["items"][0]["location"] = {"country": "CA", "precision": "country"}
        rows.append(dict(id=sample["node_id"], name=f"{sample['coin']} monitor", coin=sample["coin"],
                         connected=True, online=True, effective_ms=250, poll_ms=0,
                         last_seen=sample["sampled_at"], snapshot=sample))
    return rows


def check_live(page):
    page.locator("#mode-switch").click()
    expect(page.locator("#demo")).to_have_text("Live")
    expect(page.locator(".live-empty")).to_contain_text("Connect your first node")
    expect(page.locator(".card")).to_have_count(0)
    # This isolated context alone uses a fixture for the report stream. Keep
    # the real server, TLS session and separate settings stream in the test.
    page.add_init_script("""
        const BrowserEvents = window.EventSource
        window.EventSource = class extends EventTarget {
          constructor(url, options){
            super()
            if(url!='/api/live?compact=1')return new BrowserEvents(url,options)
            let seq = 0, seeded = false
            const send = frame => this.onmessage({data:JSON.stringify(frame)})
            window.deliver = nodes => { seq=0; seeded=true; send({nodes}) }
            window.advance = update => send({seq:++seq,...update})
            this.heartbeat=setInterval(()=>{if(seeded)advance({})},5000)
          }
          close(){clearInterval(this.heartbeat)}
        }
    """)
    page.reload()
    page.wait_for_function("() => typeof window.deliver==='function'")
    rows = fixtures()
    rows.append(dict(rows[0], id=f"{13:024x}", name="Cold standby", online=False, connected=False, snapshot=None))

    def replace(node):
        page.evaluate("row => window.advance({replace:[row]})", node)

    page.evaluate("rows => window.deliver(rows)", rows)
    expect(page.locator(".card")).to_have_count(4)
    expect(page.locator("#health")).to_have_text("3 of 4 nodes reporting")
    expect(page.locator(".card").last).to_contain_text("Offline")
    assert page.evaluate("pulses.length===0 && shown[0].k===3 && !shown[0].countryOnly && shown.some(p=>p.countryOnly)")
    # Change both counters above JavaScript's safe integer range, then test
    # a counter reset and transport reconnect without any synthetic traffic.
    peer = rows[0]["snapshot"]["peers"]["items"][0]
    peer.update(rx_bytes="9007199254740993", tx_bytes="9007199254740994")
    replace(rows[0])
    update = dict(id=rows[0]["id"], last_seen=rows[0]["last_seen"], sampled_at=rows[0]["last_seen"],
                  effective_ms=250, counters=[[0, "9007199254740994", "9007199254740997", 181, None]])
    assert page.evaluate("""update => {
        pulses=[]
        window.advance({updates:[update]})
        return pulses.length===2 && pulses[0].bytes===1 && !pulses[0].tx &&
          pulses[1].bytes===3 && pulses[1].tx
    }""", update)
    rows[0]["online"] = False
    replace(rows[0])
    rows[0]["online"] = True
    peer["rx_bytes"] = "9"
    replace(rows[0])
    assert page.evaluate("pulses.length===0")
    # A slow client getting a fresh baseline should never replay its backlog.
    peer["rx_bytes"] = "99999"
    assert page.evaluate("""row => {
        window.advance({replace:[row], reset:[row.id]})
        return pulses.length===0
    }""", rows[0])
    page.locator("#settings").click()
    expect(page.locator('#vpn-sharedBackup')).to_have_value("")
    expect(page.locator('input[name="settings-poll"][value="250"]')).to_be_checked()
    expect(page.locator("#speed")).to_have_count(0)
    page.locator("#close").click()
    page.locator(".card").nth(1).click()
    expect(page.locator("#identity h1")).to_have_text("XMR monitor")
    expect(page.locator("#miner")).to_be_visible()
    page.locator("#miner").click()
    expect(page.locator("#live-reports")).to_contain_text("XMRig")
    page.locator("#close").click()
    expect(page.locator(".block-track .block-card")).to_have_count(1)
    tip = dict(rows[1]["snapshot"]["recent"][0])
    tip["height"] += 1
    tip["hash"] = "c" * 64
    rows[1]["snapshot"]["recent"].insert(0, tip)
    replace(rows[1])
    expect(page.locator(".block-track .block-card")).to_have_count(2)
    expect(page.locator(".block-card").first).to_have_attribute("data-hash", tip["hash"])
    page.locator("nav button").nth(3).click()
    expect(page.locator("#identity h1")).to_have_text("XRP monitor")
    expect(page.locator(".ring b")).to_have_text(str(rows[2]["snapshot"]["peers"]["total"]))
    page.locator("nav button").filter(has_text="Cold standby").click()
    expect(page.locator(".sync")).to_have_text("Offline")
    expect(page.locator(".block-card")).to_have_count(0)
    page.locator("#mode-switch").click()
    expect(page.locator("#demo")).to_have_text("Simulation")
    expect(page.locator(".card")).to_have_count(3)


def check_live_preferences(desktop, mobile):
    """Live and simulation each synchronize independently, even before pairing."""
    for page in (desktop, mobile):
        page.locator("#mode-switch").click()
        expect(page.locator("#demo")).to_have_text("Live")
        page.locator("#settings").click()
        expect(page.locator("#sync-status")).to_have_text("Synced")
    desktop.locator('input[name="settings-poll"][value="2000"]').check()
    desktop.locator('#vpn-sharedBackup').select_option("Sydney")
    expect(mobile.locator('input[name="settings-poll"][value="2000"]')).to_be_checked()
    expect(mobile.locator('#vpn-sharedBackup')).to_have_value("Sydney")
    mobile.locator('[aria-label="Bitcoin color"]').fill("#ac0031")
    expect(desktop.locator('[aria-label="Bitcoin color"]')).to_have_value("#ac0031")
    for page in (desktop, mobile):
        expect(page.locator("#sync-status")).to_have_text("Synced")
        page.locator("#close").click()
        page.locator("#mode-switch").click()
        expect(page.locator("#demo")).to_have_text("Simulation")
