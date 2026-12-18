#!/usr/bin/env python3
"""Generate s9s icon PNG from blocky design"""

from PIL import Image, ImageDraw
import sys

def create_icon():
    # Create a 256x256 image with transparent background
    img = Image.new('RGBA', (256, 256), (0, 0, 0, 0))
    draw = ImageDraw.Draw(img)
    
    # Background circle (blue)
    draw.ellipse([8, 8, 248, 248], fill=(33, 150, 243, 255))
    
    # White color for letters
    white = (255, 255, 255, 255)
    
    # Blocky S (uppercase) - left side
    # Top bar
    draw.rectangle([48, 64, 112, 80], fill=white)
    # Left vertical
    draw.rectangle([48, 64, 64, 112], fill=white)
    # Middle bar
    draw.rectangle([48, 96, 112, 112], fill=white)
    # Right vertical
    draw.rectangle([96, 112, 112, 160], fill=white)
    # Bottom bar
    draw.rectangle([48, 144, 112, 160], fill=white)
    
    # Blocky 9 - middle
    # Top horizontal
    draw.rectangle([128, 64, 176, 80], fill=white)
    # Top right vertical
    draw.rectangle([160, 64, 176, 112], fill=white)
    # Middle horizontal
    draw.rectangle([128, 96, 176, 112], fill=white)
    # Bottom right vertical
    draw.rectangle([160, 112, 176, 176], fill=white)
    # Bottom horizontal
    draw.rectangle([128, 160, 176, 176], fill=white)
    
    # Blocky s (lowercase) - right side
    # Top bar
    draw.rectangle([192, 112, 224, 124], fill=white)
    # Left vertical (top part)
    draw.rectangle([192, 112, 204, 136], fill=white)
    # Middle bar
    draw.rectangle([192, 124, 224, 136], fill=white)
    # Right vertical (bottom part)
    draw.rectangle([212, 136, 224, 160], fill=white)
    # Bottom bar
    draw.rectangle([192, 148, 224, 160], fill=white)
    
    return img

if __name__ == "__main__":
    icon = create_icon()
    icon.save("s9s-icon.png")
    print("Created s9s-icon.png")