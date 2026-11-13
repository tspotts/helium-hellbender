# Highlight style gallery

Every `picker_highlight` style, drawn the same way so they compare fairly: the `hh --picker-highlight STYLE` command, then the Picker with the Query `web prod`, which lights up the matched characters in the Host list and the Source tiles. Set one in `[settings]`:

```toml
[settings]
picker_highlight = "sunset"
```

To try a style for one run without editing the file, use the flag: `hh --picker-highlight sunset` (see [Overriding a setting with a flag](configuration.md#overriding-a-setting-with-a-flag)). The [flag demo](assets/demos/flag_overrides.gif) runs it with `shuriken`, and every image below is made that way.

Static styles show a still; animated styles show a short loop. The flickering styles (`"disco"`, `"neon"`, `"glitch"`, `"sparkle"`, `"fire"`, `"lightning"`, `"stardust"`) flicker at their real speed in the loops below, at most about six changes a second; pick a steady style if that bothers you. `"binarypath"`, `"decrypt"`, `"matrix"`, `"sweep"`, `"unstable"` and `"vhstape"` play an effect, rest a moment and play it again. Each loop runs at least four seconds and long enough to show one whole pass of its style. The reference table, with how each style is drawn, is in [ui.md](ui.md#highlight-styles).

The images are rendered by `just demos` (see [CONTRIBUTING.md](../CONTRIBUTING.md)); the style list and which styles are animated come from the code. Every image types the flag over the one unchanged demo config. The typing is slowed down to be easy to follow, but the animations run at real speed so they match a real terminal.

## Static styles

The look never changes, so each image is a still.

### `"amber"`

Amber, bold, underlined.

![picker_highlight = "amber"](assets/demos/highlight/amber.png)

### `"aurora"`

Gradient from green through teal and blue to violet.

![picker_highlight = "aurora"](assets/demos/highlight/aurora.png)

### `"cyan"`

Cyan, bold, underlined.

![picker_highlight = "cyan"](assets/demos/highlight/cyan.png)


### `"ember"`

Gradient from red through orange to gold.

![picker_highlight = "ember"](assets/demos/highlight/ember.png)


### `"ocean"`

Gradient from deep blue through cyan to seafoam.

![picker_highlight = "ocean"](assets/demos/highlight/ocean.png)

### `"orchid"`

Pink text on a dim purple background.

![picker_highlight = "orchid"](assets/demos/highlight/orchid.png)

### `"pill"`

Dark text on a yellow background.

![picker_highlight = "pill"](assets/demos/highlight/pill.png)

### `"sunset"`

Gradient from purple through pink and orange to yellow, one colour per character.

![picker_highlight = "sunset"](assets/demos/highlight/sunset.png)

### `"underline"`

Bold and underlined. The default.

![picker_highlight = "underline"](assets/demos/highlight/underline.png)

## Animated styles

The colours or characters change over time, so each image is a short loop.

### `"barber"`

Red, white and blue stripes rolling along the text.

![picker_highlight = "barber"](assets/demos/highlight/barber.gif)

### `"binarypath"`

Streams of red 0s and 1s build the match, every character at once, then it settles in red, pink and pale. It takes about a second and a half, rests a moment, and plays again.

![picker_highlight = "binarypath"](assets/demos/highlight/binarypath.gif)

### `"blackhole"`

A fall into a black hole, about every two seconds. The match brightens from blue toward white as you speed up, then the tide pulls each character toward the middle of the match, the ends first: it is drawn out into a line, reddens and goes dark. One star is left at the middle, and fades. Characters are replaced while it plays but the width never changes, and unmatched characters are never touched.

![picker_highlight = "blackhole"](assets/demos/highlight/blackhole.gif)

### `"borealis"`

The `"aurora"` gradient, moving along the text.

![picker_highlight = "borealis"](assets/demos/highlight/borealis.gif)

### `"candle"`

A warm orange glow that wavers smoothly.

![picker_highlight = "candle"](assets/demos/highlight/candle.gif)

### `"comet"`

A white-hot head with a fading orange tail, looping along the text.

![picker_highlight = "comet"](assets/demos/highlight/comet.gif)

### `"crt"`

A band of light rolls along the text in teal and white, with each character flickering a little, like a scan line on an old monitor.

![picker_highlight = "crt"](assets/demos/highlight/crt.gif)

### `"cursor"`

A deep green block cursor bouncing along the matched characters only, which are bold green. Unmatched characters are never covered.

![picker_highlight = "cursor"](assets/demos/highlight/cursor.gif)

### `"decrypt"`

The matched characters scramble into random symbols, then decrypt one by one into the text, settling in the `"sunset"` colours. The effect is [Terminal Text Effects](https://chrisbuilds.github.io/terminaltexteffects/)' decrypt, played through its Go port. It takes about four seconds, holds the revealed text for about two, and plays again.

![picker_highlight = "decrypt"](assets/demos/highlight/decrypt.gif)

### `"disco"`

Every character jumps to a new hue about four times a second.

![picker_highlight = "disco"](assets/demos/highlight/disco.gif)

### `"drip"`

The same melt in braille: each matched character drips away as a braille cell that loses its top row of dots (`⣿⣶⣤⣀⡀`), in ice blue fading to navy, then rises again.

![picker_highlight = "drip"](assets/demos/highlight/drip.gif)

### `"fade"`

The whole match in one bold colour that slowly darkens from white to dark grey over about three seconds, then brightens again quickly. At its darkest the match is hard to see on a dark theme. Unmatched characters are never touched.

![picker_highlight = "fade"](assets/demos/highlight/fade.gif)

### `"fire"`

Every character flickers between red and gold.

![picker_highlight = "fire"](assets/demos/highlight/fire.gif)

### `"frost"`

Icy blue shimmer with white sparkles.

![picker_highlight = "frost"](assets/demos/highlight/frost.gif)

### `"gilded"`

Gold, with a white glint that sweeps past now and then.

![picker_highlight = "gilded"](assets/demos/highlight/gilded.gif)

### `"glitch"`

Cyan, with a few characters glitching magenta or white.

![picker_highlight = "glitch"](assets/demos/highlight/glitch.gif)

### `"heartbeat"`

The match beats twice, then rests, in red and pink.

![picker_highlight = "heartbeat"](assets/demos/highlight/heartbeat.gif)

### `"lava"`

The `"ember"` gradient, moving the other way.

![picker_highlight = "lava"](assets/demos/highlight/lava.gif)


### `"lightning"`

Dim storm blue with sudden white flashes.

![picker_highlight = "lightning"](assets/demos/highlight/lightning.gif)

### `"marquee"`

Chaser lights running along the text.

![picker_highlight = "marquee"](assets/demos/highlight/marquee.gif)

### `"matrix"`

Green code rains down over the match and resolves into the text, which settles in greens from dark to pale mint. It takes about two seconds, rests a moment, and plays again.

![picker_highlight = "matrix"](assets/demos/highlight/matrix.gif)

### `"melt"`

Every matched character melts from the top down: it sinks into a bar that gets lower (`▇▆▅▄▃▂▁`) until it is gone, in lilac fading to indigo, then rises again. Characters let go one at a time, loosely from left to right, about every five seconds. The width never changes; unmatched characters are never touched.

![picker_highlight = "melt"](assets/demos/highlight/melt.gif)

### `"neon"`

A pink sign that now and then flickers dim.

![picker_highlight = "neon"](assets/demos/highlight/neon.gif)

### `"pacman"`

A red ghost (`ᗣ`) crosses the matched characters from left to right, and about a second later Pac-Man (`ᗧ`, mouth always open) follows it. The few characters behind each glow red or yellow and cool back to blue. Then the same again from right to left, the two directions taking turns. The glyphs hop from one matched character to the next and replace the characters under them but the width never changes; unmatched characters are never touched. The Source tiles run the same chase over their matched characters.

![picker_highlight = "pacman"](assets/demos/highlight/pacman.gif)

### `"plasma"`

Two drifting sine waves interfering, in every hue.

![picker_highlight = "plasma"](assets/demos/highlight/plasma.gif)

### `"pulse"`

The whole match breathes between dim violet and gold.

![picker_highlight = "pulse"](assets/demos/highlight/pulse.gif)

### `"radar"`

A green phosphor sweep passes over the match, each character glowing white-hot as it passes and fading to dark green behind it.

![picker_highlight = "radar"](assets/demos/highlight/radar.gif)

### `"rainbow"`

Every hue, moving along the text.

![picker_highlight = "rainbow"](assets/demos/highlight/rainbow.gif)

### `"ripple"`

Rings of light spreading from the middle of the match.

![picker_highlight = "ripple"](assets/demos/highlight/ripple.gif)

### `"scanner"`

A white spotlight sweeps back and forth across a violet match.

![picker_highlight = "scanner"](assets/demos/highlight/scanner.gif)

### `"shimmer"`

The `"sunset"` gradient, moving along the text about twelve steps a second.

![picker_highlight = "shimmer"](assets/demos/highlight/shimmer.gif)

### `"shuriken"`

_Shuriken_ (SHOOR-ih-ken, /ˈʃʊrɪkɛn/; in Japanese, shu-ri-ken, "SHOO-ree-ken"): a small, flat, star-shaped blade thrown by hand, the "throwing star" of ninja films.

Matched characters in deep blue. A spinning star flies in from the right and lodges just past the end of the Host name, the matched characters flash blood red and cool back to blue, and an underline sweeps along them from the end of the name to the start. This repeats every three seconds or so. The star is drawn only in the cells a Host list row has free, and Source tiles show the blue, underlined, without it.

![picker_highlight = "shuriken"](assets/demos/highlight/shuriken.gif)

### `"sparkle"`

Amber, with characters twinkling white.

![picker_highlight = "sparkle"](assets/demos/highlight/sparkle.gif)

### `"spinline"`

A bare light-green spinner glyph (`─ \ │ /`) bouncing along the matched characters only, which are bold green, drawn in place of the matched character it is on. It moves one match about every 0.1 second and turns one frame each step: clockwise heading right, counterclockwise heading left. Unmatched characters are never covered.

![picker_highlight = "spinline"](assets/demos/highlight/spinline.gif)

### `"stardust"`

Violet with gold and white stars.

![picker_highlight = "stardust"](assets/demos/highlight/stardust.gif)

### `"sweep"`

A bright edge sweeps over the match and leaves it settled in blue, ice blue and white. It takes about three and a half seconds, rests a moment, and plays again.

![picker_highlight = "sweep"](assets/demos/highlight/sweep.gif)

### `"synthwave"`

Gradient from pink through purple to blue, moving along the text.

![picker_highlight = "synthwave"](assets/demos/highlight/synthwave.gif)

### `"tide"`

The `"ocean"` gradient, moving along the text.

![picker_highlight = "tide"](assets/demos/highlight/tide.gif)

### `"toxic"`

Gradient from lime through green to violet, moving along the text.

![picker_highlight = "toxic"](assets/demos/highlight/toxic.gif)

### `"unstable"`

The match shakes itself apart and snaps back together, settling in red, orange and cream. It takes about three and a half seconds, rests a moment, and plays again.

![picker_highlight = "unstable"](assets/demos/highlight/unstable.gif)

### `"vhstape"`

The match tears and rewinds like a worn VHS tape, then settles in pink, violet and cyan. It takes about eleven seconds, rests a moment, and plays again.

![picker_highlight = "vhstape"](assets/demos/highlight/vhstape.gif)

### `"wave"`

A swell of gold brightness travelling along the text.

![picker_highlight = "wave"](assets/demos/highlight/wave.gif)
