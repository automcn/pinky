# Native HarmonyOS through HDC

Native HarmonyOS exposes HDC USB (0xff/0x50/0x01), not Android ADB
(0xff/0x42/0x01). The native provider discovers and opens these phones
independently. Android-based Huawei phones keep the Android provider. Native support is
experimental. Discovery starts no HDC server unless macOS USB descriptors
show an eligible phone or a server already listens on the local HDC port
(default 8710, configurable through OHOS_HDC_SERVER_PORT); on Windows and
Linux only the second case is available.

## Setup

Install the official HarmonyOS/OpenHarmony SDK's host toolchains. Pinky
finds hdc through PINKY_HDC, PATH, an app's Contents/Helpers, HDC_SDK_PATH,
HDC_HOME, OHOS_SDK_HOME, or HOS_SDK_HOME. Keep the matching libusb_shared
library next to it. It also checks typical DevEco Studio and Command Line Tools SDK directories, as documented by Huawei. Pinky downloads nothing and never restarts a shared
HDC server. macOS also discovers the USB interface without an SDK.

Enable USB debugging and trust the computer if asked. The initial listing
may briefly show Unauthorized during the handshake; subsequent discovery
updates it. An already trusted computer needs no new prompt. Add phone
replaces the ADB switches and Companion steps with the native state.

An authorized phone with UITest is online. Missing SDK tools and
unavailable control tools are separate from authorization, using the
additive Info.SetupCheck field. Existing drivers keep their default.

## Operations and limits

- Observe the focused UITest component tree with bounds, labels, roles,
  states and stable resource paths. OCR fills in image buttons only when
  the gateway allows capture.
- Tap, long press, swipe, Home, Back and common navigation keys. Mirror
  gestures coalesce into a UITest action when the finger lifts. Power and
  automatic unlocking are absent.
- List bundle IDs and localized labels; six workers reduce a 300-label
  first read from about 55 s to 7 s, with later reads cached. Launch only
  public main abilities found in bundle metadata. System/clone
  classification is not yet provided by the bundle list.
- Return screenshot images in memory. Native JPEG capture avoids the
  large PNG transfer cost on busy home screens; base64 avoids HDC shell
  control-byte conversion. Temporary device files use unique
  names and are removed after reads, including failed reads.
- Show a screenshot-based H.264 live preview at up to 2 fps with Pinky's
  native H.264 encoder (VideoToolbox on macOS, the existing bundled
  encoder path on Windows). Linux has no native encoder yet; screenshots
  and tree-based control remain available. No external ffmpeg command is
  required.

The mirror batches each pair of lock/window guards and captures/transports
JPEGs in one shell session with trap-based cleanup. It encodes each image
without waiting for another capture.

Input cancels an in-flight optional preview capture, then performs its own
fresh lock check. Preview captures use at most 1600 pixels on the long side;
the host restores the native coordinate space before encoding. Full-resolution
agent screenshots and OCR are unchanged. The original display dimensions
are checked on every scaled capture, so rotation restarts the stream.

Text entry supports appending a single line in a focused ArkUI RichEditor.
The driver checks the gateway-approved bundle, the foreground window, and
the native focused leaf before calling UITest. Ambiguous focus and other
control types return unsupported. Use phone_type with append=true and
submit=false, verify the draft, then tap the app's Send button. UITest
may use the phone clipboard for non-ASCII text.
Recents, background displays, file transfer and physical-input detection
are also absent. Rotation restarts a preview with its new dimensions.

## Policy and lifecycle

Agent actions retain gateway scopes, read-only mode, blocked apps and
approvals. No automatic grant or bypass is added. SceneBoard is a system
launcher so Home works within app-scoped tasks. Reads, captures and input
serialize per device. Locked phones and unknown lock states receive no
input or screenshots. OCR checks MayCapture and rejects foreground
changes. Only the focused window tree is returned. Unknown system panels
and visible notification surfaces prevent capture instead of exposing
another app. Preview frames become blank when capture is refused.
Screenshots and images stay in memory; nothing from a real screen is
committed. Native temporary outputs are removed after each read.

## Verification

Run make check and go test -race ./internal/driver/harmony.

For real-device checks, set PINKY_HDC to the SDK tool and PINKY_DEVICE to
the serial, then run through scripts/devlock.sh <serial>:

go test -tags device ./internal/driver/harmony -run TestDeviceNativeControl -v -count=1

On 2026-11-09 a Huawei MIA-AL00 reporting OpenHarmony 7.0.0.111 / API 26
was tested over USB on an Apple silicon Mac with hdc 3.2.0b. An initial
Unauthorized result settled to Connected and the log reported
' daemonauthstatus = SUCCESS '. No new phone prompt was necessary.

The real-device smoke test listed 300 bundles, launched Calculator,
observed its 1224x2776 interface, verified a tap by a changed displayed
value, checked screenshot/input dimensions, consumed H.264 preview frames,
and returned Home. It used no personal app, credentials, install, settings
change or power action, and persisted no real-screen artifact. Synthetic
UI tests cover setup and the ready checkup in English, Chinese and Japanese.
The native desktop app also passed its checkup and displayed the real Home
screen after switching screenshot transport to JPEG over base64.

The Calculator latency smoke test measured first preview packet arrival
from about 5.06 s to 1.49 s, and a tap during mirroring from 2.03 s to
0.69 s after batching, immediate encoding and input preemption. Scaled
preview captures took 1.18–1.27 s versus 1.48–1.63 s at full resolution
in the same run. These are USB measurements on this phone, not latency
guarantees. The screenshot transport still limits smoothness; it is not a
continuous on-device video stream. TestDevicePreviewLatency measures the
same safe Calculator/Home path without storing any screen artifact.

Windows/Linux provider builds compile; real operation there is unverified.
SDK-free USB discovery is macOS-only. HDC TCP listings are parsed but real
TCP operation is unverified. This is an initial native driver, not Android
feature parity.

References: [Huawei HDC](https://developer.huawei.com/consumer/en/doc/harmonyos-guides/hdc/),
[Huawei UITest](https://developer.huawei.com/consumer/en/doc/harmonyos-guides/uitest-guidelines/).

## Port to v2026.1127.5

The native driver was ported from the November 9 implementation onto
upstream release v2026.1127.5 (69332573). Android, iOS and iOS Simulator
provider registration remain intact. The HDC provider implements the
desktop's device limiter: when PINKY_DEVICES is set, it excludes other
phones before making device-specific HDC requests. A regression test
covers both HDC listings and SDK-free USB discovery. The locale catalogs
were regenerated from the latest three translations.

A separate local test executable can be built with
`CGO_ENABLED=0 go build -tags e2e -o build/pinky-harmonyos-e2e ./cmd/pinky`.
Use a separate PINKY_HOME, PINKY_PLATFORMS=harmonyos and PINKY_DEVICES set
to the explicitly selected device ID; set PINKY_HDC to an installed
official HDC tool. Do not replace
the existing application or share its configuration while testing.

## Huawei nova 14 Pro acceptance, November 27, 2026

CoBeing Companion used Pinky's local stdio MCP gateway on macOS to open
Soul (`com.soul.soulapp`) on a Huawei nova 14 Pro (MIA-AL00) over USB/HDC.
The read-only session verified the foreground bundle. The send test used
a separately authorized write-capable session scoped to Soul. Pinky had
previously rejected the same operation while the client had read-only access.

In the selected conversation, UITest reported focused buttons while the
ArkUI focus tree identified a native RichEditor. With the driver at
`9e63c101`, Companion appended one Chinese test message using
`phone_type` with `append: true` and `submit: false`. When Soul displayed
the conversation list during verification, the client stopped before Send.
After reopening the conversation through Pinky, Companion matched the title
and the retained draft, tapped Send once, then observed the exact text in
the chat history and the empty composer. The owner did not type, paste or
tap on the phone. This run verifies local USB operation and the sender's
chat history; remote transport and recipient-side delivery were not tested.


## Review follow-up

The bundled policy now includes native HarmonyOS finance and password
vault bundle IDs, Settings, permission manager, messaging, phone, browser
and app-store IDs. The IDs for the native banks and vault were checked
against bundle metadata only, without opening those apps. No new system
allow-list category was added; the existing finance/password deny and
settings approval rules apply. The encoder conversion is shared with the
iOS screenshot path. The older demo-only video.FrameStream extensions
are removed.


Local review follow-up verification: full Go build, vet and tests passed
on the Apple silicon Mac, including the native H.264 first-frame test
and the HarmonyOS race suite. USB device discovery passed on the nova
14 Pro. The Calculator native-control rerun stopped when the foreground
changed during OCR; the hardware mirror and approval/typing demonstration
are therefore not yet accepted for this revision. No personal screen
recording was retained. The installed Pinky application was not replaced.

## Structured observation follow-up (separate from the upstream review)

The observer respects OCR=false, distinguishes auto OCR from explicit
OCRAll, and detects sparse focused windows or large native Web/Canvas/
XComponent regions instead of treating any unnamed icon as missing text.
It captures once and recognizes only the selected regions in auto mode,
mapping results back to the original screen coordinates. Reads interrupt
optional preview captures. The lock/window guards are batched; the
UITest layout dump, read and cleanup use one shell. An unchanged,
already-labelled screen with cached app name takes three HDC commands
instead of six, as checked by a synthetic runner test.

The focus window is checked before and after the tree and screenshot
reads, and the gateway capture authorization is checked again before
returning OCR. If optional OCR fails or the tree changes, a fresh,
validated structured screen is returned as partial; explicit full OCR
reports failure rather than merging stale pixel results. Native
RichEditor nodes, when exposed by UITest, normalize to input. The
driver's existing verified-focus typing and gateway policies remain
unchanged. No new output schema or platform-specific Soul workflow is
introduced here. Hardware timings and OCR coverage are not claimed
until a stable, non-personal phone screen can be measured.


## Experimental programmatic observation (separate follow-up)

The native retained UI nodes now carry an observation-local child path
internally, separate from the existing stable reference key. The MCP
observer can return versioned JSON and visible parent refs, with optional
root/depth filtering. No native path, identifier, internal input content
or hint is included in this response. Text-format calls are unchanged.
The gateway is still the authority for device scope, policy, stale refs
and approvals. This is a separate follow-up, not a requirement for the
native-driver PR. See [MCP reference](../mcp.md#structured-screen-observations-experimental).

## Chat action latency on the Mac host

In the November 28 investigation, the active rich-editor build predated the
structured observation optimization. An unnamed button could trigger a full
screenshot, Vision recognition and a second layout even during an OCR-off
settle probe. Each standalone action also starts with a fresh read. The
gateway polls drivers without a native Settler, then reads the result after
the action. The fallback previously checked its deadline between polls,
allowing a single slow read to exceed the whole wait budget.

The host sampled existing HDC child process lifetimes at roughly 150 ms
resolution while a separate task used the phone. Only operation categories
and timings were retained. In a 19.86 s recorded input step, four layout
dumps occupied about 4.9 s, four layout reads about 1.3 s, and four
snapshot/encode/return commands about 4.4 s. During a 16.13 s tap the same
categories occupied about 4.9, 1.2 and 4.5 s. These are overlapping host
activity windows (including preview work), not an exclusive per-call trace.
Command runtimes include device execution and process/transport overhead;
they do not isolate USB wire time. History step durations start inside the
gateway and exclude the initial action read.

A local Vision replay of a previously recorded 408 x 925 frame upscaled to
1224 x 2776 took 340 ms on the first run and 137–169 ms on six warm runs.
The archived frame has less detail than the live source. No live capture
or phone command was issued by the profiler.

The integration already combines layout dump/read/cleanup and skips pixel
reads on well-labelled screens. The polling fallback now also propagates
its own deadline to reads and sleeps. The final result read keeps the
original call context. A regression with a 900 ms layout and a 180 ms
wait measured 902 ms before and 181 ms after. This measures only the settle
phase. Driver cancellation and cleanup can add overhead on hardware.
Run `go test ./internal/gateway -run TestPollingSettleBoundsSlowLayoutRead`
and `go test ./internal/driver/harmony -run TestObserveStructuredReadUsesThreeCommands`.
End-to-end measurements on the new build are pending a free device.

### Candidate device check

With 6d6e819b serving the desktop socket, ordinary MCP observations of the
same chat took 2.42, 2.11 and 1.89 seconds. One input took 10.37 seconds.
The send returned uncertain after 22.08 seconds; a separate 2.11-second
observation verified a single outgoing bubble. These are elapsed tool
times, excluding model think time, lease acquisition and peer response.
The earlier comparable input samples were 26.50 and 32.92 seconds, and
the earlier verified send took 26.54 seconds. One send is insufficient
to establish a tail-latency improvement.

For the follow-up build the lock probe preempts optional mirror capture
and fallback settling avoids launching another layout read when its last
read duration exceeds the remaining budget. It still waits until the
deadline and the action still needs its final full observation. The
follow-up build was not started on the occupied phone.

During a normal conversation the timed build took 10.18 seconds to enter
text and 7.68 seconds to confirm one outgoing message. A slow release
sample showed the gateway waiting in dropTraffic for the proxy setup
mutex. A simultaneous macOS sample showed a pending Keychain read.
Release now clears the task's capture store and omitted-request count
without acquiring the proxy setup mutex. TestReleaseWhileCaptureSetupIsBusy
holds that mutex throughout release to reproduce the original stall.
The affected device release took 224.712 seconds end to end, including
224.706 seconds in traffic cleanup. After the fix a read-only check on
the same device released in 0.006 seconds end to end (one sample).

For Soul send taps, verify the result on the first screen read, following
agent-desktop's action/verification pattern. A cleared composer and a new
matching outgoing bubble in the chat list suffice. This does not mark the
screen as stable for reuse by another action. Three ordinary replies took
10.36, 10.46 and 10.40 seconds from tap call to returned confirmation
(the last used the final bounded probe). The preceding build took 13.68,
13.32 and 13.10 seconds on the same phone. These are tool round trips,
not measurements of network delivery or peer receipt.

### Tap preflight

Three earlier Soul sends averaged 10.40 s round trip and 2.59 s inside
the recorded action. Each targeted an unnamed button with a separate
native Send text node at its center. The earlier calls had no preflight
trace. To reproduce the mechanism without sending anything, tap the
unnamed Storage row or its visible text in Settings. Both open the same
page. Times in seconds, measured with a read-only task on the same phone:

| Build and ref | Native screen read | Policy OCR | Rule evaluation | Client round trip |
| --- | ---: | ---: | ---: | ---: |
| Baseline, row | 2.122 | 6.745 | 0.000024 | 14.529 |
| Combined observation, row (two samples) | 2.170 / 3.876 | 4.016 / 3.989 | <0.0002 | 11.577 / 13.487 |
| Combined observation, text (two samples) | 1.847 / 4.058 | <0.000001 | <0.0001 | 7.191 / 9.687 |

Policy OCR includes device capture, transfer, recognition and layout
verification. It is not pure OCR model time. Each Settings navigation
also spends about 5.3–5.7 s executing the tap and reading its result;
that part is outside preflight and differs from a chat send.
The desktop client round trip minus the measured gateway action ranged
from 7 to 50 ms in these samples. Three no-input local MCP validation
calls measured 0.375–0.888 ms outside the handler. For future taps
scripts/mcpcall reports this difference using the handler duration in
MCP response metadata. The gateway logs phase durations without labels,
coordinates or message contents.

### Reconnecting over Wi-Fi

Choose HarmonyOS Wi-Fi under Add phone and enter the IPv4 address and
port shown in Wireless debugging. Reconnect on an offline HarmonyOS
Wi-Fi phone retries its last address and leaves the address editable
if it fails. Both actions use HDC and verify its TCP target is connected.
The UI reconnect button restored a Huawei nova 14 Pro (MIA-AL00) after
disconnecting its HDC session with USB unplugged and host retries paused.
Run TestDeviceHarmonyWiFiReconnectButton with the device build tag, the
device lock, PINKY_DEVICE set to the connected IP:port and PINKY_HDC set
to the HDC executable.

On macOS a manual wireless connection records a hash of the phone's UDID
and its Wi-Fi interfaces. Discovery checks saved addresses on the current
subnet, matching ARP neighbors, and the local gateway at the saved HDC
port. After an identity match, Pinky routes the existing device ID to the
new endpoint and shows that address in the phone header. Removed or paused
phones are excluded from automatic reconnects. Isolated device selections
do not enable roaming. A changed HDC port can be entered manually.
