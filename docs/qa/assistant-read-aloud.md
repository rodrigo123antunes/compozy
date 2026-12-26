# Assistant response read aloud (#2591)

Read a completed assistant response in the web or desktop app by selecting its speaker button. The controls below the transcript let you pause, resume, stop or read again even after the original message scrolls off-screen.

In Settings → General → Read aloud, choose On-device (default) or Configured speech endpoint. In On-device mode, set the language, an installed voice and speed. Automatic language uses the application locale; automatic voice chooses a local voice with a matching language. Choose another language or install an appropriate operating-system voice if the control is unavailable. Some Chromium/Electron builds and operating systems do not expose local voices. Device preferences apply to the next playback and are not daemon configuration. On-device mode never selects a network voice or external endpoint. The feature does not save speech audio or response text.

For bounded renderer work, speech preparation rejects responses above 4,096 parts or 200,000 raw Markdown UTF-16 code units before Markdown parsing. Spoken text remains limited to 100,000 Unicode codepoints, split into segments of at most 600 codepoints; oversized responses are rejected, never silently truncated.

## Optional endpoint-backed playback (#2592)

An operator may configure an OpenAI-compatible endpoint in Settings → General → Assistant speech endpoint (or the `[session.speech]` TOML block). Set its full synthesis URL, model, voice, and timeout (default 30s, range 1s–2m). HTTPS or loopback HTTP is allowed; URL credentials, query strings, fragments, redirects and reuse of model credentials are not supported. Settings apply after a daemon restart; clear the URL to disable. This is independent of composer dictation.

Select Configured speech endpoint in the device playback settings, then click Read aloud. Before the first transfer, confirm the selected computer and sanitized endpoint origin. Changing the computer or configuration requires fresh consent. Visible assistant prose is sent in bounded segments via the selected daemon; no automatic fallback to local or external synthesis occurs. Speed is applied by the player. The daemon accepts audio/mpeg, up to 4 MiB per segment and two concurrent requests; it does not cache audio.

## Focused QA (not yet executed on real devices)

Repeat in the web app and packaged desktop app, in English and Brazilian Portuguese:

1. Open a settled assistant response with headings, lists, emphasis, a link, and a code block. The speaker reads the prose and link label, not the URL, markup, code block, reasoning or tool payload. The original copy action still copies the full Markdown.
2. Check the user, empty, tool-only, code-only, failed and still-running messages. They have no actionable speaker. Authorized read-only settled history offers the same actions.
3. Read a long response; pause, resume, stop, let it finish, then read again. Scroll the message outside the virtual viewport; the pinned controls remain usable.
4. Start another message in a second pane. Playback switches to that message. Close the previous pane; the new playback continues. Close or navigate away from the owning pane, change computers or sign out; playback stops. Collapse inherited history while it is reading; playback stops.
5. Pick a language, installed voice and speed; reload and verify the preferences. Remove the compatible voice or use a device with no local voices. The control is unavailable rather than sending text to a remote service.
6. Use keyboard navigation and a screen reader; verify accessible names, playback state, and language changes. Verify no new prompt or microphone permission request and no TTS network request. Exercise the existing composer dictation separately.

7. With endpoint mode selected but no endpoint configured, verify the speaker is unavailable and no synthesis POST occurs. Configure a controlled compatible endpoint, restart, and verify consent shows the computer and origin (not credentials or path). Cancel and verify zero transfers; confirm and check only the visible response segments arrive.
8. Repeat a read on the same computer and revision, then change the configuration and restart the daemon. Verify a stale revision produces an explicit error and the new destination requires consent. Repeat on another computer; verify the local daemon does not receive the remote response text. Sign out, switch accounts, and navigate away while a request is pending.
9. Exercise cancellation before audio is returned, pause while awaiting synthesis, stop during playback, speed, replay, audio decode error, provider timeout, busy response, and incorrect MIME/oversized response. The renderer must release its object URL and never synthesize via another engine automatically. Confirm dictation remains independent.

Mocked engine tests can establish the renderer's selection and state contract, but do not establish actual audible output or OS voice availability. Record real-device evidence and current-head CI before merging the PR.

