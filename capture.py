"""Screen capture + JPEG encoding. Tries mss first, falls back to Pillow."""

import io

from PIL import Image


class ScreenGrabber:
    def __init__(self, scale: float = 1.0, quality: int = 60, fake_color=None):
        self.scale = scale
        self.quality = quality
        self._mss = None
        self._fake_color = fake_color
        if fake_color is None:
            try:
                import mss

                self._mss = mss.mss()
            except Exception:
                self._mss = None

    def grab_image(self) -> Image.Image:
        if self._fake_color is not None:
            return Image.new("RGB", (1280, 720), self._fake_color)
        if self._mss is not None:
            shot = self._mss.grab(self._mss.monitors[1])
            return Image.frombytes("RGB", shot.size, shot.bgra, "raw", "BGRX")
        from PIL import ImageGrab

        return ImageGrab.grab().convert("RGB")

    def grab_jpeg(self) -> bytes:
        img = self.grab_image()
        if self.scale != 1.0 and self.scale > 0:
            img = img.resize(
                (
                    max(1, int(img.width * self.scale)),
                    max(1, int(img.height * self.scale)),
                ),
                Image.BILINEAR,
            )
        buf = io.BytesIO()
        img.save(buf, format="JPEG", quality=self.quality)
        return buf.getvalue()
