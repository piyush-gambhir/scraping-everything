from __future__ import annotations


def configure_download(driver, download_directory: str):
    """Configure Chromium-based browsers to download files to a given directory."""
    driver.command_executor._commands["send_command"] = (
        "POST",
        "/session/$sessionId/chromium/send_command",
    )
    params = {
        "cmd": "Page.setDownloadBehavior",
        "params": {"behavior": "allow", "downloadPath": download_directory},
    }
    driver.execute("send_command", params)
