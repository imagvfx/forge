# Thumbnail Format

Thumbnails are stored as lossy WebP at quality 90, fitting in 512x288, and
shown in a 256x144 CSS pixel box. This note explains why.

## Image Ratio

Thumbnails keep the image ratio and have no margins. A frame that is not
16:9 is stored smaller than 512x288, and the page, Excel and canal fill the
rest with their own background. Baked-in margins would show as black or
white boxes on a background of the other color. Thumbnails uploaded before
this keep their margins until they are uploaded again.

## WebP Instead of PNG

PNG is lossless, so photo-like frames stay large. At 256x144, PNG averaged
about 52KB per frame, and lossy WebP at q75 to q85 was 4.5KB to 6.7KB.
Lossless WebP was about 36KB, so it does not save much over PNG.

Lossy WebP keeps alpha, so transparent images stay transparent.

deepteams/webp and gen2brain/webp gave about the same sizes. deepteams/webp
was about 3 times faster and is pure Go, so it was chosen. It needs Go 1.24.

Old thumbnails are still PNG. The server and canal detect the format from
the data instead of assuming PNG.

## Why 256x144 Looks Blurry on HiDPI Screens

Page sizes are in CSS pixels. A HiDPI screen with a device pixel ratio of 2
draws each CSS pixel as 2x2 screen pixels, so a 256x144 thumbnail box covers
512x288 screen pixels.

A 256x144 image in that box is stretched 2 times. The browser fills the new
pixels by interpolation, which only averages neighbors and cannot add detail.
Sharp edges spread over two or three pixels and look soft. Text and icons on
the same page are drawn at the full screen resolution, which makes the
thumbnail look even softer.

The detail was already lost when the source was resized to 256x144. Raising
the quality does not help: at q95 the error against a 512x288 reference
stayed around 26dB PSNR.

`image-rendering: pixelated` turns off the interpolation, but it shows blocks
instead, which does not suit photos.

## Size Against Quality at Equal Bytes

Measured on 40 frames from the open movie Tears of Steel. The 1x column
compares against a 256x144 reference, the 2x column against 512x288.

- 256x144 q95: 11.8KB, 37.4dB at 1x, 25.9dB at 2x
- 384x216 q80: 9.8KB, 33.8dB at 1x, 30.3dB at 2x
- 512x288 q70: 11.5KB, 32.2dB at 1x, 33.2dB at 2x

At the same bytes, a bigger image with lower quality is much better on HiDPI
screens and a bit worse on 1x screens. The 1x numbers are a little unfair to
the bigger images, since resizing them again also counts as error.

At the full 1920x1080 size, even q90 needed over 200KB, and 30KB meant q8.
Beyond 512x288 the screen cannot show the extra pixels, so the bytes are
better spent on quality.

## Costs

Measured on one frame with pure Go code on one CPU core, each about 30KB:

- 256x144: encode 8ms, decode 1.1ms, 144KB decoded
- 512x288: encode 20ms, decode 2.7ms, 576KB decoded
- 960x540: encode 103ms, decode 6ms, 2MB decoded
- 1920x1080: encode 359ms, decode 21ms, 7.9MB decoded

Resizing the source takes another 30 to 55ms, which depends on the source
size, not the thumbnail size.

- Encoding runs once on upload. It only matters for bulk imports: 300 shots
  take about 6 seconds at 512x288 and about 2 minutes at 1920x1080.
- Decoding runs in each browser. Browsers use libwebp with SIMD, so they
  should be faster than these numbers.
- Scaling to the box size is done by the GPU while compositing, so it is
  nearly free.
- Memory is the cost users can feel. A decoded 512x288 thumbnail takes 576KB,
  so 800 shots would take up to about 450MB, 4 times the 256x144 size.
  Thumbnails use `loading="lazy"`, and browsers drop offscreen decoded images
  from a limited cache, so the real use should be lower.

## Choice

512x288 matches a 2x screen exactly. Quality 90 averaged 24KB on the test
frames, q80 15KB and q70 11.5KB. q90 was chosen after comparing them on
screen.

AVIF was not tested. It is usually 20 to 30 percent smaller than WebP, which
is only a few KB per thumbnail. There is no mature pure Go encoder, encoding
and decoding are heavier, and support in the canal web view differs by
platform.

## Excel Export

Excel cannot show WebP, so the Excel download and backup use a JPEG fitting
in 192x108 at quality 90, called tiny. Uploads store the tiny JPEG next to
the WebP. Old thumbnails do not have one, so an export converts them on the
spot and stores the result. It is derived data, so this write skips the
access check and the log.

Measured on a download of 800 shots, converting one by one:

- One thumbnail: decode 2.6ms, `ApproxBiLinear` resize 0.5ms, PNG encode
  1.7ms.
- PNG: 4.7 seconds, 33KB per picture. `BestSpeed` saved only 0.4 seconds.
- JPEG: 3.7 seconds, 7.6KB per picture, and the file shrank from 1.48MB to
  0.47MB.
- Stored tiny JPEG: 0.43 seconds as an admin, 0.6 seconds as a normal user.

JPEG has no alpha, so transparent parts are filled with white.

The sheet is streamed, so excelize places pictures as if the cells had the
default size. The export also sets the column width and row height on the
file side, so the picture scale and offset can center the tiny JPEG in its
cell.

Converting in goroutines was tried and dropped to keep the code simple.

The column is named `*thumbnail`, not `thumbnail`. Bulk update reads only a
column named `thumbnail`, so uploading an exported file does not replace the
stored thumbnails with these small JPEGs. Files exported before this change
still have a `thumbnail` column and would do so.
