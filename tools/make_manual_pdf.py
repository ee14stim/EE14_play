# Generates EE14Play_User_Manual.pdf from the behaviour implemented in main.go.
from reportlab.lib.pagesizes import A4
from reportlab.lib.units import mm
from reportlab.lib import colors
from reportlab.lib.styles import getSampleStyleSheet, ParagraphStyle
from reportlab.lib.enums import TA_CENTER
from reportlab.platypus import (BaseDocTemplate, Frame, PageTemplate,
                                Paragraph, Spacer, Table, TableStyle,
                                PageBreak, HRFlowable)

OUT = r"c:\dev\EE14\EE14_play\EE14Play_User_Manual.pdf"

ACCENT = colors.HexColor("#2F6F8F")
LIGHT = colors.HexColor("#EAF1F5")
DARK = colors.HexColor("#22303A")

styles = getSampleStyleSheet()
h1 = ParagraphStyle("H1", parent=styles["Heading1"], textColor=ACCENT,
                    spaceAfter=6, fontSize=18)
h2 = ParagraphStyle("H2", parent=styles["Heading2"], textColor=DARK,
                    spaceBefore=14, spaceAfter=4, fontSize=13)
body = ParagraphStyle("Body", parent=styles["BodyText"], fontSize=10,
                      leading=14, spaceAfter=6)
mono = ParagraphStyle("Mono", parent=body, fontName="Courier", fontSize=9,
                      leading=12, leftIndent=8)
small = ParagraphStyle("Small", parent=body, fontSize=8.5, textColor=colors.grey)
title = ParagraphStyle("Title", parent=styles["Title"], textColor=ACCENT,
                       fontSize=26, spaceAfter=4)
subtitle = ParagraphStyle("Sub", parent=body, alignment=TA_CENTER,
                          textColor=colors.grey, fontSize=12)

cell = ParagraphStyle("Cell", parent=body, fontSize=9, leading=12,
                      spaceAfter=0)
head = ParagraphStyle("Head", parent=cell, fontName="Helvetica-Bold",
                      textColor=colors.white)

def _wrap(cellval, style):
    """reportlab only wraps text inside Paragraphs, so plain strings in
    table cells are converted here."""
    if isinstance(cellval, Paragraph):
        return cellval
    return Paragraph(str(cellval), style)

def table(rows, widths):
    fixed = [[_wrap(c, head if i == 0 else cell) for c in r]
             for i, r in enumerate(rows)]
    t = Table(fixed, colWidths=widths, repeatRows=1)
    t.setStyle(TableStyle([
        ("BACKGROUND", (0, 0), (-1, 0), ACCENT),
        ("FONTSIZE", (0, 0), (-1, -1), 9),
        ("ROWBACKGROUNDS", (0, 1), (-1, -1), [colors.white, LIGHT]),
        ("GRID", (0, 0), (-1, -1), 0.4, colors.HexColor("#B8C4CC")),
        ("VALIGN", (0, 0), (-1, -1), "TOP"),
        ("TOPPADDING", (0, 0), (-1, -1), 4),
        ("BOTTOMPADDING", (0, 0), (-1, -1), 4),
        ("LEFTPADDING", (0, 0), (-1, -1), 6),
    ]))
    return t

story = []

# ---- Cover -------------------------------------------------------------
story.append(Spacer(1, 60 * mm))
story.append(Paragraph("EE14Play", title))
story.append(Paragraph("User Manual", subtitle))
story.append(Spacer(1, 8 * mm))
story.append(HRFlowable(width="60%", thickness=2, color=ACCENT,
                        hAlign="CENTER"))
story.append(Spacer(1, 8 * mm))
story.append(Paragraph(
    "A compact desktop audio player for .wav and .mp3 files, "
    "built with Go and the Ebiten game engine.", subtitle))
story.append(Spacer(1, 4 * mm))
story.append(Paragraph(
    "Program entry point: <b>main.go</b> (module <i>ee14play</i>) &nbsp;·&nbsp; "
    "Executable: <b>ee14play.exe</b>", small))
story.append(Spacer(1, 4 * mm))
story.append(Paragraph(
    "Manual generated 2026-12-28 · covers flags, controls and features as "
    "implemented in main.go", small))
story.append(PageBreak())

# ---- 1 Overview ----------------------------------------------------------
story.append(Paragraph("1. Overview", h1))
story.append(Paragraph(
    "EE14Play is a small, fast, frameless-capable audio player. It opens a "
    "folder of .wav and .mp3 files (files directly inside the folder, "
    "sub-folders are ignored), shows the waveform of the current track and "
    "lets you play, pause, seek, skip, change volume, pin the window on "
    "top, apply a band-pass filter, rate tracks by moving them into star "
    "folders, and save favourite positions to a text file.", body))
story.append(Paragraph(
    "The window starts at 920 × 170 logical pixels and can be resized down "
    "to 520 × 130. Two interfaces are available: <b>dark</b> (modern flat "
    "look) and <b>retro</b> (oscilloscope / CRT look). Press <b>V</b> at "
    "any time to switch.", body))

story.append(Paragraph("1.1 Quick start", h2))
story.append(Paragraph("• Double-click <b>ee14play.exe</b>, or run it from a terminal.", body))
story.append(Paragraph("• Drag a folder (or a single audio file) onto the "
                       "window while it is running to load it.", body))
story.append(Paragraph("• Or drop a folder / file onto the executable "
                       "icon (drag-and-drop onto .exe), or pass it as an "
                       "argument: <font face='Courier'>ee14play.exe C:\\Music</font>.", body))
story.append(Paragraph("• Press <b>Space</b> to play or pause.", body))

# ---- 2 Starting ----------------------------------------------------------
story.append(Paragraph("2. Starting the player", h1))

story.append(Paragraph("2.1 Command-line flags", h2))
story.append(table([
    ["Flag", "Default", "Description"],
    [Paragraph("<font face='Courier'>-dir</font>", mono), "&quot;.&quot;",
     "Folder with .wav / .mp3 files to play (only files directly inside it "
     "are listed)."],
    [Paragraph("<font face='Courier'>-top</font>", mono), "false",
     "Start with the window always on top of other windows."],
    [Paragraph("<font face='Courier'>-theme</font>", mono), "dark",
     "Interface to start with: <b>dark</b> or <b>retro</b>. Press V while "
     "running to switch. An unknown value stops the player with an error "
     "message."],
    [Paragraph("<font face='Courier'>-shot</font>", mono), "(none)",
     "Development aid: render one frame after a short warm-up, write it to "
     "this PNG file and exit (needs a display)."],
], [45 * mm, 20 * mm, None]))
story.append(Spacer(1, 4))
story.append(Paragraph(
    "Usage line: <font face='Courier'>ee14play.exe [flags] [folder-or-audio-file]</font>", body))
story.append(Paragraph(
    "A folder or audio file dropped onto the executable is passed as the "
    "positional argument and takes precedence over <font face='Courier'>-dir</font>. "
    "If the positional argument is a single audio file, the player opens "
    "that file's folder with the file selected. Paths containing spaces "
    "that get split into several arguments by a launcher are joined back "
    "together automatically.", body))

story.append(Paragraph("2.2 Drag-and-drop", h2))
story.append(Paragraph("• <b>Onto the .exe</b>: opens the dropped folder, "
                       "or the folder of the dropped audio file with that "
                       "track selected.", body))
story.append(Paragraph("• <b>Onto the window</b>: switches the player the "
                       "same way at runtime. If several items are dropped, "
                       "the first folder wins; otherwise the first dropped "
                       ".wav/.mp3 file is used.", body))

story.append(Paragraph("2.3 Startup errors", h2))
story.append(table([
    ["Message (on stderr)", "Meaning"],
    ["&quot;… is not a folder or audio file&quot;",
     "The -dir value or dropped path does not exist."],
    ["load font / load mono font",
     "An embedded font could not be loaded (broken build)."],
    ["open audio device",
     "No usable audio output device was found."],
    ["theme error",
     "-theme was set to something other than dark or retro."],
], [70 * mm, None]))

# ---- 3 Interface ---------------------------------------------------------
story.append(Paragraph("3. The interface", h1))
story.append(Paragraph(
    "The window has a 36-pixel toolbar at the top and a waveform panel "
    "below it. The status line shows the track position, the track number, "
    "format (e.g. <i>MP3 192 kbps</i>), sample rate, channel mode, bit "
    "depth and current volume, for example:", body))
story.append(Paragraph("0:42.3 / 3:58.1 &nbsp;·&nbsp; 3 / 7 · MP3 192 kbps · "
                       "44100 Hz · Stereo · 16-bit · Vol 80%", mono))
story.append(Paragraph(
    "When the native window bar is hidden (B key or BAR button), the "
    "header strip can be dragged to move the window.", body))

story.append(Paragraph("3.1 Toolbar buttons", h2))
story.append(table([
    ["Button", "Function"],
    ["PLAY / ❚❚", "Toggle play / pause."],
    ["PREV", "Previous track (wraps around to the last track)."],
    ["NEXT", "Next track (wraps around to the first track)."],
    ["ON TOP", "Pin the window above all other windows (or unpin)."],
    ["FILTER", "Open / close the band-filter dropdown with two sliders: "
               "lower (high-pass) and upper (low-pass), 500 Hz – 20 kHz. "
               "Drag a slider to set its cutoff; the two cutoffs "
               "cannot cross."],
    ["BAR", "Hide / show the native window bar (title bar with min, max, "
            "close buttons)."],
], [35 * mm, None]))
story.append(Spacer(1, 4))
story.append(Paragraph(
    "In the retro interface the lit colours follow the player state: "
    "PLAY glows green while playing, ON TOP yellow while pinned, FILTER "
    "red while the filter is active or its menu is open, and BAR blue "
    "while the bar is hidden. PREV and NEXT are momentary and flash for "
    "200 ms after a click.", body))

story.append(Paragraph("3.2 Mouse controls", h2))
story.append(table([
    ["Action", "Result"],
    ["Click a toolbar button", "Activates the button (see above)."],
    ["Click / drag inside the waveform", "Scrubs (seeks) to the position "
     "under the cursor."],
    ["Drag the header strip (top, with the file name)", "Moves the window "
     "(works with the native bar hidden)."],
    ["Drag a slider in the filter menu", "Adjusts that cutoff frequency."],
    ["Mouse wheel (anywhere)", "Volume up / down in 5% steps."],
    ["Drop a folder or .wav/.mp3 onto the window", "Loads that folder or "
     "selects that file."],
], [60 * mm, None]))

story.append(Paragraph("3.3 Keyboard controls", h2))
story.append(table([
    ["Key", "Action"],
    ["Space", "Play / pause."],
    ["← / →", "Seek backwards / forwards by 5 seconds."],
    ["P / N", "Previous / next track."],
    ["Home", "Restart the current track (rewind to 0:00)."],
    ["+ / − (main row or numpad)", "Volume up / down by 5%."],
    ["T", "Toggle always-on-top."],
    ["B", "Toggle the native window bar."],
    ["V", "Switch interface between dark and retro."],
    ["F", "Open / close the band-filter menu."],
    ["Shift + F", "Turn the band filter on / off (with toast confirmation)."],
    ["G", "Save the current position and file name to "
          "<font face='Courier'>good feelings.txt</font>."],
    ["1 – 5 (or numpad)", "Rate the track: the file is moved to a star "
                          "folder next to the other tracks (see §4.3)."],
    ["Esc", "Close the filter menu; if the menu is closed, stop playback "
            "and rewind to 0:00."],
    ["Ctrl + Q", "Quit (equivalent to closing the window)."],
], [45 * mm, None]))

story.append(PageBreak())

# ---- 4 Features ----------------------------------------------------------
story.append(Paragraph("4. Features in detail", h1))

story.append(Paragraph("4.1 Playback and playlists", h2))
story.append(Paragraph(
    "The player scans the chosen folder for .wav and .mp3 files (case "
    "insensitive) and sorts them by name. The first track is selected at "
    "startup. Tracks are decoded in the background while playback of the "
    "current track continues, and the previous and next tracks are "
    "pre-loaded so switching tracks is instant. When a track ends, the "
    "player automatically moves to the next file and stays paused. "
    "Selection wraps around at both ends of the list.", body))

story.append(Paragraph("4.2 Band filter and &quot;good feelings&quot;", h2))
story.append(Paragraph(
    "The filter menu offers two sliders covering 500 Hz to 20 kHz: the "
    "lower one acts as a high-pass and the upper one as a low-pass, so "
    "together they form a band. The filter is enabled automatically for "
    "every track, except files whose name contains &quot;500-20k&quot; "
    "(those are already pre-filtered), and can be toggled with Shift+F.", body))
story.append(Paragraph(
    "Pressing <b>G</b> appends a line <font face='Courier'>m:ss.t&lt;TAB&gt;filename</font> "
    "for the current position to <b>good feelings.txt</b> in the track's "
    "folder. If that folder is read-only the file is written to your home "
    "folder instead. A short confirmation toast appears in the window.", body))

story.append(Paragraph("4.3 Rating tracks (keys 1–5)", h2))
story.append(Paragraph(
    "Rating keys move the current audio file into a numbered star folder "
    "created next to the music files. Note the inverted numbering: "
    "the lower the key, the higher the rating.", body))
story.append(table([
    ["Key", "Destination folder"],
    ["1", "5_1-stars"],
    ["2", "4_2-stars"],
    ["3", "3_3-stars"],
    ["4", "2_4-stars"],
    ["5", "1_5-stars"],
], [30 * mm, None]))
story.append(Spacer(1, 4))
story.append(Paragraph(
    "The folder is created if it does not exist; rating again into the "
    "same rating is a no-op. The window title and the internal playlist "
    "are updated to the new location.", body))

story.append(Paragraph("4.4 Themes", h2))
story.append(Paragraph(
    "<b>dark</b>: a flat modern look. <b>retro</b>: an oscilloscope/CRT "
    "style with a bezel around the waveform, LED-style time readout and "
    "beveled buttons that light up according to player state. Switch with "
    "the V key; playback, volume and the filter settings carry over "
    "untouched.", body))
# ---- 5 Troubleshooting ---------------------------------------------------
story.append(Paragraph("5. Troubleshooting", h1))
story.append(table([
    ["Symptom", "What to do"],
    ["No sound", "Check the OS volume and that an audio output device "
                 "exists; the player exits with an error at startup if no "
                 "device can be opened."],
    ["Player quits immediately after a -theme value",
     "The theme name was misspelled; use only <b>dark</b> or <b>retro</b>."],
    ["Track will not appear in the list",
     "Only .wav and .mp3 files directly inside the chosen folder are "
     "listed; sub-folders are ignored."],
    ["&quot;Rated …&quot; toast reports a move error",
     "The destination star folder could not be created or the file is "
     "locked; close other programs using the file and try again."],
    ["good feelings.txt not saved where expected",
     "The track folder is read-only; check <b>good feelings.txt</b> in "
     "your home folder — the toast shows the exact path used."],
], [60 * mm, None]))

story.append(Spacer(1, 10))
story.append(HRFlowable(width="100%", thickness=0.5, color=colors.grey))
story.append(Paragraph(
    "Generated from the source of main.go (module ee14play). Behaviour "
    "described here reflects the implementation as of 2026-12-28.", small))

def footer(canvas, doc):
    canvas.saveState()
    canvas.setFont("Helvetica", 8)
    canvas.setFillColor(colors.grey)
    canvas.drawString(20 * mm, 12 * mm, "EE14Play User Manual")
    canvas.drawRightString(A4[0] - 20 * mm, 12 * mm, "Page %d" % doc.page)
    canvas.restoreState()

doc = BaseDocTemplate(OUT, pagesize=A4,
                      leftMargin=20 * mm, rightMargin=20 * mm,
                      topMargin=18 * mm, bottomMargin=20 * mm,
                      title="EE14Play User Manual", author="EE14Play")
frame = Frame(doc.leftMargin, doc.bottomMargin, doc.width, doc.height, id="f")
doc.addPageTemplates([PageTemplate(id="all", frames=[frame], onPage=footer)])
doc.build(story)
print("wrote", OUT)