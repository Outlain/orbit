"""Check management controls on a signed-in mobile viewport."""
from pathlib import Path
import secrets
from playwright.sync_api import expect


def check_manager(page, key):
    page.locator("#manage").click()
    box = page.locator("#orbit-manager")
    expect(box).to_be_visible()
    box.locator('#pairing input[name="name"]').fill("Bitcoin one")
    box.get_by_role("button", name="Create pairing code").click()
    expect(box.locator("#pair-pin")).to_be_visible()
    assert box.locator("#pair-pin").evaluate("(el) => el.textContent.length===64")
    assert box.locator("#pair-code").evaluate("(el) => el.textContent.length===24")
    assert box.evaluate("(el) => el.scrollWidth <= el.clientWidth + 1")
    box.get_by_role("button", name="History").click()
    expect(box.locator("#manage-body")).to_contain_text("30-day history")
    box.get_by_role("button", name="Backups").click()
    try:
        box.locator('input[name="key"]').fill(key)
        box.locator('input[name="passphrase"]').fill(secrets.token_urlsafe(24))
        with page.expect_download(timeout=25_000) as download:
            box.get_by_role("button", name="Download encrypted backup").click()
        archive = Path(download.value.path())
        assert archive.read_bytes().startswith(b"age-encryption.org/v1")
        download.value.delete()
    except Exception:
        raise AssertionError("Authenticated backup download failed") from None
    box.get_by_role("button", name="Close management").click()
    expect(box).to_be_hidden()
