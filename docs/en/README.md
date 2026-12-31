# Serein

> This document is machine-translated from the Chinese version and may contain inaccuracies.

[简体中文](../../README.md)

A software update tracker with decentralized rules.

Unlike other software updaters, Serein does not provide a centralized update-checking API.  
All update rules rely on rule tables contributed by users, fetching version information directly from the corresponding software's official sources.  
Rule tables are distributed in a decentralized manner; anyone can maintain and distribute them independently without trusting a centralized service.

Built-in rule source: [Vanadiry/SereinRulesList](https://github.com/Vanadiry/SereinRulesList)  
Because Serein's parsing engine directly parses web pages and other data, it is not limited to monitoring software. Almost anything that can be seen can be tracked.

<img src="/docs/image/readme-01.png" width="500"/>
<img src="/docs/image/readme-02.png" width="500"/>

## Usage

Please read [docs/guide](guide.md) to learn how to use Serein.  
If upgrading from an older version, please read the [migration guide](MIGRATION.md).

Serein offers Desktop and Server modes.  
Both have identical functionality and behavior. The Desktop version runs as a desktop application, while Server displays the frontend in a browser.

### Serein Desktop

Simply download the installer for your platform and run it after installation.

On macOS, opening the program may show "not opened, cannot verify...". This is because I don't have the money to buy a $99/year Apple certificate.  
After installation, open Terminal, type `xattr -cr `, drag the Serein app into the Terminal window, and press Enter.

On Windows, opening the installer or Server program for the first time may trigger the blue Defender window because I also don't have the money to buy a Microsoft certificate...  
Just click "More info" and then "Run anyway".

On Linux, please use Server or build it yourself, because there are too many distributions and package managers for me to test them all.

### Serein Server

On macOS and Linux, run `chmod +x` before starting, then run `./serein-server-xxx`.  
On Windows, simply double-click to run.

Keep the terminal window open while running. After starting, the program will automatically open the browser.  
If the browser does not open automatically, visit `http://127.0.0.1:12510` (or the address and port in your configuration).

## Contributing and License

Thank you for your willingness to contribute data to Serein. Please read the [contributing guide](CONTRIBUTING.md).  
This repository is licensed under the [GNU Affero General Public License v3.0](../../LICENSE) (AGPL-3.0-only). Contributions submitted to Serein are released under the same license by default.  

Copyright © 2026-2027 Vanadiry
