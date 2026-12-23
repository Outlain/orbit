"""Run against a fresh Orbit test instance with a disposable access key."""

from pathlib import Path
import shutil
import sys

from playwright.sync_api import expect, sync_playwright
from live_browser import check_live, check_live_preferences
from manager_browser import check_manager
from node_browser import check_live_nodes, check_offline_nodes


def open_settings(page):
    expect(page.locator("#demo")).to_have_text("Simulation")
    expect(page.locator(".cards .card")).to_have_count(3)
    page.locator("#settings").click()
    expect(page.locator("dialog:has(#content)")).to_be_visible()
    expect(page.locator("#sync-status")).to_have_text("Synced")


def sign_in(browser, url, key, errors, mobile=False):
    context = browser.new_context(
        viewport={"width": 390, "height": 844} if mobile else {"width": 1440, "height": 960},
        is_mobile=mobile,
        has_touch=mobile,
        ignore_https_errors=True,  # Local test server with its own certificate.
    )

    def check_response(response):
        if response.status >= 400 and response.request.resource_type in {
            "script", "stylesheet", "font", "fetch", "xhr", "eventsource"
        }:
            errors.append(f"{response.request.resource_type} HTTP {response.status}")

    page = context.new_page()
    page.on("response", check_response)
    page.on("pageerror", lambda _: errors.append("uncaught JavaScript error"))
    page.on("crash", lambda _: errors.append("renderer crash"))
    page.goto(url)
    # Playwright's failure diagnostics for fill() may include the input value.
    try:
        field = page.locator('input[name="key"]')
        field.fill(key)
        field.press("Enter")
        page.locator("#settings").wait_for()
    except Exception:
        raise RuntimeError("Orbit sign-in failed") from None
    open_settings(page)
    return page


def check_shared_settings(page):
    expect(page.locator("dialog:has(#content)")).to_be_visible()
    expect(page.locator('input[name="projection"][value="map"]')).to_be_checked()
    expect(page.locator("#globe-options")).to_have_attribute("aria-label", "Map controls")
    expect(page.locator('input[name="settings-poll"][value="500"]')).to_be_checked()
    expect(page.locator("#poll-frequency")).to_have_text("2 polls per second")
    expect(page.locator('[aria-label="Bitcoin color"]')).to_have_value("#1482db")
    expect(page.locator("#vpn-shared")).to_have_value("São Paulo")
    expect(page.locator("#speed")).to_have_value("0.3")
    expect(page.locator("#mine")).not_to_be_checked()
    expect(page.locator("#sync-status")).to_have_text("Synced")


def check_pages(page):
    page.locator("#close").click()
    for index, name in enumerate(("Bitcoin", "Monero", "XRP"), start=1):
        page.locator("nav button").nth(index).click()
        expect(page.locator("#identity h1")).to_have_text(f"{name} Node")
        expect(page.locator(".block-track .block-card").first).to_be_visible()
        if name == "Monero":
            expect(page.locator("#miner")).to_be_hidden()
    page.locator("nav button").first.click()
    expect(page.locator(".cards .card")).to_have_count(3)


def run(browser, url, key):
    errors = []
    desktop = sign_in(browser, url, key, errors)
    mobile = sign_in(browser, url, key, errors, mobile=True)

    # Keep both dialogs open. The second device should not need a refresh.
    desktop.locator('input[name="projection"][value="map"]').check()
    desktop.locator('input[name="settings-poll"][value="500"]').check()
    desktop.locator('[aria-label="Bitcoin color"]').fill("#1482db")
    expect(mobile.locator('input[name="projection"][value="map"]')).to_be_checked()
    expect(mobile.locator('input[name="settings-poll"][value="500"]')).to_be_checked()
    expect(mobile.locator('[aria-label="Bitcoin color"]')).to_have_value("#1482db")

    mobile.locator("#vpn-shared").select_option("São Paulo")
    mobile.locator("#speed").select_option("0.3")
    mobile.locator("#mine").uncheck()
    check_shared_settings(desktop)
    check_shared_settings(mobile)

    for page in (desktop, mobile):
        page.reload()
        open_settings(page)
        check_shared_settings(page)
        check_pages(page)
    check_live(desktop)
    check_live(mobile)
    check_live_nodes(desktop, mobile)
    check_live_preferences(desktop, mobile)
    for page in (desktop, mobile):
        open_settings(page)
        check_shared_settings(page)
        page.locator("#close").click()
    check_manager(mobile, key)
    check_offline_nodes(browser)
    if errors:
        raise AssertionError(f"Orbit browser errors: {len(errors)} ({errors[0]})")


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit("Usage: python3 tests/browser.py URL ACCESS_KEY_FILE")
    chrome = shutil.which("google-chrome") or shutil.which("google-chrome-stable") or shutil.which("chromium")
    if not chrome:
        sys.exit("Chrome or Chromium is required for the browser test")
    expect.set_options(timeout=15_000)
    with sync_playwright() as playwright:
        browser = playwright.chromium.launch(executable_path=chrome, headless=True)
        try:
            run(browser, sys.argv[1], Path(sys.argv[2]).read_text().strip())
        finally:
            browser.close()
    print("Desktop and mobile settings, navigation and live report checks passed.")
