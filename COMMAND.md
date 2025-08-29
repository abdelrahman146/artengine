# ashe and pikachu (Catch them all)
```bash
gen input/ashe-pikachu.jpg output --size "1680x1080" --image-size "800x1080" --image-position "0x0" --bg-fit \
--bg-position "0x0" --bg-color "28303a" --border 1 --border-color "#141417" --tile-size 16 \
--message "catch\\nthem\\nall" --message-color "#ffffff" --message-position "36x23" --message-size 0.5 --message-char-space 0.25 --message-line-height 0.5
```

## blackops
```bash
gen input/blackops.jpg output --size "1920x670" --image-size "1920x670" \
--bg-position "center 70%" --border 2 --border-color "#101010" --tile-gap 1 --tile-gap-color "#101010" \
--tile-size 16 --bg-color "#333333" --message "black ops" --message-size 0.5 --message-char-space 0.5 --message-position "3x5"
```

## fortnite
```bash
gen input/fortnite.jpg output --size "1920x670" --image-size "1920x670" \
--bg-position "center 70%" --border 2 --border-color "#101010" --tile-gap 1 --tile-gap-color "#101010" \
--tile-size 16 --bg-color "#333333" --message "fortnite" --message-size 0.5 --message-char-space 0.15 --message-position "95x35"
```

## generic
```bash
gen input/image.jpg output --output-format "png" --size "1920x670" --bg-color "#333333" \
--image-size "1920x670" --image-position "0x0" \
--bg-position "center" \
--border 1 --border-color "#101010" \
--tile-size 32 --tile-gap 1 --tile-gap-color "#101010" \
--message "" message-color "#ffffff" --message-position "3x5" --message-size 0.5 --message-char-space 0.5 --message-line-height 0.5
```