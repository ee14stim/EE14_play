# Builds EE14Play_User_Manual.pdf — a fresh user manual for EE14Play.
#
# Table wrapping guarantees:
#   * every cell is a Paragraph (reportlab only wraps Paragraphs, never plain
#     strings), so long text wraps inside the cell instead of overflowing;
#   * every table lists explicit numeric column widths that add up exactly to
#     the usable frame width (170 mm), so columns can never grow past the page;
#   * tables repeat their header row and split row-by-row across pages.
import os

from reportlab.lib.pagesizes import A4
from reportlab.lib.units import mm
from reportlab.lib import colors
from reportlab.lib.styles import getSampleStyleSheet, ParagraphStyle
from reportlab.lib.enums import TA_CENTER
from reportlab.platypus import (BaseDocTemplate, Frame, PageTemplate,
                                Paragraph, Spacer, Table, TableStyle,
                                PageBreak, HRFlowable, Image)

ROOT = r"c:\dev\EE14\EE14_play"
OUT = os.path.join(ROOT, "EE14Play_User_Manual.pdf")
SHOT_RETRO = os.path.join(ROOT, "interface_retro.png")
SHOT_DARK = os.path.join(ROOT, "interface_dark.png")
SHOT_WAVE = os.path.join(ROOT, "interface", "interface.png")

PAGE_W = A4[0]
MARGIN = 20 * mm
FRAME_W = PAGE_W - 2 * MARGIN  # 170 mm usable width

ACCENT = colors.HexColor("#4A6741")   # olive, matches the retro case
LIGHT = colors.HexColor("#EEF2EA")
GRID = colors.HexColor("#AAB8A4")
DARKTXT = colors.HexColor("#22301F")

styles = getSampleStyleSheet()
title = ParagraphStyle("Title", parent=styles["Title"], textColor=ACCENT,
                       fontSize=28, spaceAfter=4)
subtitle = ParagraphStyle("Sub", parent=styles["BodyText"], alignment=TA_CENTER,
                          textColor=colors.grey, fontSize=12)
h1 = ParagraphStyle("H1", parent=styles["Heading1"], textColor=ACCENT,
                    fontSize=17, spaceBefore=16, spaceAfter=6)
h2 = ParagraphStyle("H2", parent=styles["Heading2"], textColor=DARKTXT,
                    fontSize=12.5, spaceBefore=12, spaceAfter=4)
body = ParagraphStyle("Body", parent=styles["BodyText"], fontSize=10,
                      leading=14, spaceAfter=6)
bullet = ParagraphStyle("Bullet", parent=body, leftIndent=12, bulletIndent=2,
                        spaceAfter=3)
mono = ParagraphStyle("Mono", parent=body, fontName="Courier", fontSize=9,
                      leading=12, leftIndent=8)
caption = ParagraphStyle("Caption", parent=body, fontSize=8.5,
                         textColor=colors.grey, alignment=TA_CENTER,
                         spaceBefore=2, spaceAfter=10)
small = ParagraphStyle("Small", parent=body, fontSize=8.5, textColor=colors.grey)

cell = ParagraphStyle("Cell", parent=body, fontSize=9, leading=12, spaceAfter=0)
head = ParagraphStyle("Head", parent=cell, fontName="Helvetica-Bold",
                      textColor=colors.white)


def make_table(rows, col_mm):
    """Build a table whose cells always wrap.

    col_mm are explicit column widths in millimetres; they must sum to the
    frame width. Each cell becomes a Paragraph so reportlab wraps it.
    """
    widths = [w * mm for w in col_mm]
    data = [[Paragraph(str(c), head if i == 0 else cell)
             for c in row] for i, row in enumerate(rows)]
    t = Table(data, colWidths=widths, repeatRows=1, splitByRow=1,
              hAlign="CENTER")
    t.setStyle(TableStyle([
        ("BACKGROUND", (0, 0), (-1, 0), ACCENT),
        ("ROWBACKGROUNDS", (0, 1), (-1, -1), [colors.white, LIGHT]),
        ("GRID", (0, 0), (-1, -1), 0.4, GRID),
        ("VALIGN", (0, 0), (-1, -1), "TOP"),
        ("TOPPADDING", (0, 0), (-1, -1), 3),
        ("BOTTOMPADDING", (0, 0), (-1, -1), 3),
        ("LEFTPADDING", (0, 0), (-1, -1), 6),
        ("RIGHTPADDING", (0, 0), (-1, -1), 6),
    ]))
    return t


def screenshot(path, caption_text):
    """Embed a 920x170 screenshot scaled to the full frame width."""
    from PIL import Image as PILImage
    w, h = PILImage.open(path).size
    img = Image(path, width=FRAME_W, height=h * (FRAME_W / w))
    return [img, Paragraph(caption_text, caption)]


story = []

# ---- Cover -----------------------------------------------------------
story.append(Spacer(1, 45 * mm))
story.append(Paragraph("EE14Play", title))
story.append(Paragraph("User Manual", subtitle))
story.append(Spacer(1, 6 * mm))
story.append(HRFlowable(width="60%", thickness=2, color=ACCENT, hAlign="CENTER"))
story.append(Spacer(1, 6 * mm))
story.append(Paragraph(
    "A compact desktop audio player for .wav and .mp3 files with a "
    "waveform display, band filter and two interfaces.", subtitle))
story.append(Spacer(1, 8 * mm))
story += screenshot(SHOT_WAVE,
                    "Figure 0 - EE14Play in its retro interface while playing "
                    "a track")
story.append(Spacer(1, 30 * mm))
story.append(Paragraph("Executable: ee14play.exe (Windows) / ee14play (Linux, macOS)",
                       small))
story.append(Paragraph("Manual generated 2026-12-28 from the source code.", small))
story.append(PageBreak())

# ---- 1 Overview ------------------------------------------------------
story.append(Paragraph("1. Overview", h1))
story.append(Paragraph(
    "EE14Play is a small, fast audio player. It opens a folder of .wav and .mp3 "
    "files (only files directly inside the folder; sub-folders are ignored), "
    "shows the waveform of the current track, and lets you play, pause, seek, "
    "skip, change volume, pin the window on top, apply a band-pass filter, "
    "rate tracks by moving them into star folders, and save favourite positions "
    "to a text file.", body))
story.append(Paragraph(
    "The window starts at 920 x 170 logical pixels and can be resized down to "
    "520 x 130. Two interfaces are available: <b>retro</b> (bench-oscilloscope "
    "look - the default) and <b>dark</b> (flat modern look). Press <b>V</b> at "
    "any time to switch.", body))

story.append(Paragraph("1.1 Quick start", h2))
for line in (
    "Double-click <b>ee14play.exe</b>, or run it from a terminal.",
    "Drag a folder (or a single audio file) onto the window while it is "
    "running to load it.",
    "Or drop a folder / file onto the executable icon, or pass it as an "
    "argument: <font face='Courier'>ee14play.exe C:\\Music</font>.",
    "Press <b>Space</b> to play or pause; click or drag in the waveform to "
    "scrub.",
):
    story.append(Paragraph("&bull;&nbsp;&nbsp;" + line, bullet))

# ---- 2 Starting ------------------------------------------------------
story.append(Paragraph("2. Starting the player", h1))
story.append(Paragraph("2.1 Command line", h2))
story.append(Paragraph(
    "<font face='Courier'>ee14play [flags] [folder-or-audio-file]</font>", body))
story.append(Paragraph(
    "A folder or audio file dropped onto the executable arrives as the "
    "positional argument and takes precedence over <font face='Courier'>-dir</font>. "
    "If it is a single audio file, the player opens that file's folder with "
    "the file selected. Paths containing spaces that a launcher splits into "
    "several arguments are joined back together automatically.", body))

story.append(Paragraph("2.2 Flags", h2))
story.append(make_table([
    ["Flag", "Default", "Description"],
    ["-dir", "&quot;.&quot;",
     "Folder with .wav / .mp3 files to play. Only files directly inside it "
     "are listed; sub-folders are ignored."],
    ["-top", "false",
     "Start with the window always on top of other windows."],
    ["-theme", "retro",
     "Interface to start with: dark or retro. Press V while running to "
     "switch. An unknown value stops the player with an error message."],
    ["-shot", "(none)",
     "Development aid: render one frame after a short warm-up, write it to "
     "this PNG file and exit (needs a display)."],
], [28, 22, 120]))

story.append(Paragraph("2.3 Drag and drop", h2))
for line in (
    "<b>Onto the .exe</b>: opens the dropped folder, or the folder of the "
    "dropped audio file with that track selected.",
    "<b>Onto the window</b>: switches the player the same way at runtime. If "
    "several items are dropped, the first folder wins; otherwise the first "
    "dropped .wav/.mp3 file is used.",
):
    story.append(Paragraph("&bull;&nbsp;&nbsp;" + line, bullet))
story += screenshot(SHOT_RETRO,
                    "Figure 1 - Retro interface waiting for input: the empty "
                    "scope shows the drop hint and the scanned folder")

story.append(Paragraph("2.4 Startup errors", h2))
story.append(make_table([
    ["Message (on stderr)", "Meaning"],
    ["&quot;... is not a folder or audio file&quot;",
     "The -dir value or the dropped path does not exist."],
    ["load font / load mono font",
     "An embedded font could not be loaded (broken build)."],
    ["open audio device",
     "No usable audio output device was found."],
    ["unknown theme ...",
     "-theme was set to something other than dark or retro."],
], [65, 105]))

# ---- 3 Interface -----------------------------------------------------
story.append(Paragraph("3. The interface", h1))
story.append(Paragraph(
    "The window has a toolbar at the top and a waveform panel below it. The "
    "status line shows the track position, the track number, format "
    "(e.g. <i>MP3 192 kbps</i>), sample rate, channel mode, bit depth and "
    "current volume, for example:", body))
story.append(Paragraph(
    "0:42.3 / 3:58.1 &nbsp;·&nbsp; 3 / 7 · MP3 192 kbps · 44100 Hz · "
    "Stereo · 16-bit · Vol 80%", mono))
story += screenshot(SHOT_WAVE,
                    "Figure 2 - Waveform display: the current track drawn on "
                    "the CRT, with the playhead position marked")

story.append(Paragraph("3.1 Toolbar buttons", h2))
story.append(make_table([
    ["Button", "Function"],
    ["PLAY / pause",
     "Toggle play / pause. Lit green (retro) while playing."],
    ["PREV", "Previous track; wraps around to the last track."],
    ["NEXT", "Next track; wraps around to the first track."],
    ["ON TOP", "Pin the window above all other windows (or unpin). Lit "
               "yellow (retro) while pinned."],
    ["FILTER",
     "Open / close the band-filter dropdown with two sliders: lower "
     "(high-pass) and upper (low-pass), 500 Hz to 20 kHz. Drag a slider to "
     "set its cutoff; the two cutoffs cannot cross. Lit red (retro) while "
     "the filter is active or its menu is open."],
    ["BAR",
     "Hide / show the native window bar (title bar with min, max and close "
     "buttons). Lit blue (retro) while the bar is hidden. With the bar "
     "hidden the window is moved by dragging the header strip."],
], [34, 136]))

story.append(Paragraph("3.2 Mouse controls", h2))
story.append(make_table([
    ["Action", "Result"],
    ["Click a toolbar button", "Activates the button (see above)."],
    ["Click / drag inside the waveform",
     "Scrubs (seeks) to the position under the cursor."],
    ["Drag the header strip (top, with the file name)",
     "Moves the window (works with the native bar hidden)."],
    ["Drag a slider in the filter menu", "Adjusts that cutoff frequency."],
    ["Mouse wheel (anywhere)", "Volume up / down in 5% steps."],
    ["Drop a folder or .wav/.mp3 onto the window",
     "Loads that folder, or selects that file within its folder."],
], [65, 105]))

story.append(Paragraph("3.3 Keyboard controls", h2))
story.append(make_table([
    ["Key", "Action"],
    ["Space", "Play / pause."],
    ["Left / Right arrow", "Seek backwards / forwards by 5 seconds."],
    ["P / N", "Previous / next track."],
    ["Home", "Restart the current track (rewind to 0:00)."],
    ["+ / - (main row or numpad)", "Volume up / down by 5%."],
    ["T", "Toggle always-on-top."],
    ["B", "Toggle the native window bar."],
    ["V", "Switch interface between retro and dark."],
    ["F", "Open / close the band-filter menu."],
    ["Shift + F", "Turn the band filter on / off (toast confirms)."],
    ["G",
     "Save the current position and file name to "
     "<font face='Courier'>good feelings.txt</font> (see section 4.2)."],
    ["1 - 5 (or numpad)",
     "Rate the track: the file is moved to a star folder next to the music "
     "(see section 4.3)."],
    ["Esc",
     "Close the filter menu; if the menu is closed, stop playback and "
     "rewind to 0:00."],
    ["Ctrl + Q", "Quit (equivalent to closing the window)."],
], [50, 120]))


# ---- 4 Features ------------------------------------------------------
story.append(Paragraph("4. Features in detail", h1))

story.append(Paragraph("4.1 Playback and playlist", h2))
story.append(Paragraph(
    "The player scans the chosen folder for .wav and .mp3 files (case "
    "insensitive), sorted by name; the first track is selected at startup. "
    "Tracks are decoded in the background, and the previous and next tracks "
    "are pre-loaded so switching tracks is instant. When a track ends, the "
    "player moves to the next file and stays paused (no autoplay). Selection "
    "wraps around at both ends of the list.", body))

story.append(Paragraph("4.2 Band filter and &quot;good feelings&quot;", h2))
story.append(Paragraph(
    "The filter menu offers two sliders covering 500 Hz to 20 kHz: the lower "
    "one acts as a high-pass and the upper one as a low-pass, so together "
    "they form a band. The filter is enabled automatically for every track, "
    "except files whose name contains &quot;500-20k&quot; (those are already "
    "pre-filtered), and can be toggled with Shift+F.", body))
story.append(Paragraph(
    "Pressing <b>G</b> appends a line "
    "<font face='Courier'>m:ss.t&lt;TAB&gt;filename</font> for the current "
    "position to <b>good feelings.txt</b> in the track's folder. If that "
    "folder is read-only the file is written to your home folder instead. A "
    "short confirmation toast appears in the window showing the exact path.",
    body))

story.append(Paragraph("4.3 Rating tracks (keys 1-5)", h2))
story.append(Paragraph(
    "Rating keys move the current audio file into a numbered star folder "
    "created next to the music files. Note the inverted numbering: the "
    "lower the key, the higher the rating.", body))
story.append(make_table([
    ["Key", "Destination folder", "Meaning"],
    ["1", "5_1-stars", "Five stars - best"],
    ["2", "4_2-stars", "Four stars"],
    ["3", "3_3-stars", "Three stars"],
    ["4", "2_4-stars", "Two stars"],
    ["5", "1_5-stars", "One star - worst"],
], [20, 50, 100]))
story.append(Spacer(1, 4))
story.append(Paragraph(
    "The folder is created if it does not exist; rating again into the same "
    "rating is a no-op. The window title and the internal playlist are "
    "updated to the new location.", body))

story.append(Paragraph("4.4 Interfaces (themes)", h2))
story.append(Paragraph(
    "<b>retro</b> (default): bench-oscilloscope style with an olive metal "
    "case, a brass-framed green CRT for the waveform, an LED time readout "
    "and beveled buttons that light up according to player state. "
    "<b>dark</b>: a flat modern look. Switch with the <b>V</b> key; "
    "playback, volume and filter settings carry over untouched. Start "
    "directly in one with <font face='Courier'>-theme retro</font> or "
    "<font face='Courier'>-theme dark</font>.", body))
story += screenshot(SHOT_DARK,
                    "Figure 3 - Dark interface, switched on with the V key")

# ---- 5 Troubleshooting -----------------------------------------------
story.append(Paragraph("5. Troubleshooting", h1))
story.append(make_table([
    ["Symptom", "What to do"],
    ["No sound",
     "Check the OS volume and that an audio output device exists; the "
     "player exits with an error at startup if no device can be opened."],
    ["Player quits immediately after passing -theme",
     "The theme name was misspelled; use only dark or retro."],
    ["Track will not appear in the list",
     "Only .wav and .mp3 files directly inside the chosen folder are "
     "listed; sub-folders are ignored."],
    ["Rating toast reports a move error",
     "The destination star folder could not be created or the file is "
     "locked; close other programs using the file and try again."],
    ["good feelings.txt not saved where expected",
     "The track folder is read-only; check good feelings.txt in your home "
     "folder - the toast shows the exact path used."],
], [60, 110]))

story.append(Spacer(1, 3))
story.append(HRFlowable(width="100%", thickness=0.5, color=colors.grey,
                        spaceAfter=3))
story.append(Paragraph(
    "EE14Play User Manual - generated from the ee14play source code.", small))


def footer(canvas, doc):
    canvas.saveState()
    canvas.setFont("Helvetica", 8)
    canvas.setFillColor(colors.grey)
    canvas.drawString(MARGIN, 12 * mm, "EE14Play User Manual")
    canvas.drawRightString(PAGE_W - MARGIN, 12 * mm, "Page %d" % doc.page)
    canvas.restoreState()


doc = BaseDocTemplate(OUT, pagesize=A4,
                      leftMargin=MARGIN, rightMargin=MARGIN,
                      topMargin=18 * mm, bottomMargin=20 * mm,
                      title="EE14Play User Manual", author="EE14Play")
frame = Frame(doc.leftMargin, doc.bottomMargin, doc.width, doc.height, id="f")
doc.addPageTemplates([PageTemplate(id="all", frames=[frame], onPage=footer)])
doc.build(story)
print("wrote", OUT)
story.append(PageBreak())