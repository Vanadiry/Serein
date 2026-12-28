# Getting Started

> This document is machine-translated from the Chinese version and may contain inaccuracies.

[简体中文](../guide.md)

Please make sure you have read at least everything here before continuing to use Serein.

Serein relies on Trackers and rule tables to operate.  
A Tracker is a list that records the IDs of software you want to check for updates.  
Based on the ID, the program looks it up in the rules and uses the found rule to obtain the new version number and download link.

The default rule source [SereinRulesList](https://github.com/Vanadiry/SereinRulesList) is maintained by Vanadiry.  
If you need new rules, you can create them yourself, or submit an Issue or PR in the default rule source repository.

## Contents

- [Configuration](config.md)
- [Downloader](downloader.md)
- [Tracker](tracker.md)
- [Backup](backup.md)

## Basic Usage

1. Start Serein.
2. On first use, go to the "Rules" page and click "Fetch Rules" in the top-right corner to fetch the rule tables.
3. On the "Rules" page, search for the software you want to track and click "Track" to add it to the current workspace's default Tracker. You can also manually edit files under `workspaces/<id>/tracker/`.
4. Go back to the "Apps" page and select a Tracker. You can see the check actions in the top bar.

For actual usage, try it yourself; I believe you will immediately understand how to use it.  
For more configuration and feature documentation, see the contents above.

## Locked Versions

If, for some reason, you want to check a software's version but do not want to confirm an update.  
You can click the "Edit" button on the app row and enable "Lock Version".

After locking:

- Updates are still checked normally, and the current version, latest version, and download link are still displayed
- The program treats it as "no update" and does not count it toward the update count
- The version cannot be confirmed; it can only be edited manually

Lock state is saved per app ID in the corresponding workspace's `workspaces/<id>/user/lock.json`.
