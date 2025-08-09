import os
import ffmpeg
from concurrent.futures import ProcessPoolExecutor, as_completed
from mutagen.mp3 import MP3
from mutagen.id3 import ID3, APIC, error

from utils.logger import setup_logger

logger = setup_logger(__name__)

def embed_thumbnail_mutagen(audio_path, thumbnail_path):
    """
    Embeds a thumbnail image into an MP3 file using mutagen.

    Args:
        audio_path (str): Path to the MP3 file.
        thumbnail_path (str): Path to the thumbnail image (JPEG or PNG).

    Returns:
        bool: True if embedding was successful, False otherwise.
    """
    try:
        audio = MP3(audio_path, ID3=ID3)
    except error:
        audio = MP3(audio_path)
        audio.add_tags()

    try:
        with open(thumbnail_path, 'rb') as img:
            audio.tags.add(
                APIC(
                    encoding=3,         # 3 is for utf-8
                    mime='image/jpeg',  # image/jpeg or image/png
                    type=3,             # 3 is for the cover image
                    desc='Cover',
                    data=img.read()
                )
            )
    except Exception as e:
        logger.error(f"Failed to embed thumbnail using mutagen: {e}")
        return False

    try:
        audio.save()
        logger.info(f"Thumbnail embedded using mutagen for: {audio_path}")
        return True
    except Exception as e:
        logger.error(f"Failed to save MP3 file after embedding thumbnail: {e}")
        return False

def convert_video_to_audio(
    video_path,
    output_format="mp3",
    output_path="./tmp/media/converted/audio",
):
    """
    Converts a video file to an audio file with embedded thumbnail and metadata.

    Args:
        video_path (str): Path to the input video file.
        output_format (str, optional): Format of the output audio file.
            Defaults to "mp3".
        output_path (str, optional): Directory where the output audio file will be saved.
            Defaults to "./tmp/media/converted/audio".

    Returns:
        str: Path to the output audio file if successful, None otherwise.
    """
    try:
        # Validate input video path
        if not os.path.exists(video_path):
            logger.error(f"Input video file not found: {video_path}")
            return None

        # Create output directory if it doesn't exist
        os.makedirs(output_path, exist_ok=True)

        # Construct output file paths
        filename = os.path.splitext(os.path.basename(video_path))[0]
        output_audio_path = os.path.join(output_path, f"{filename}.{output_format}")
        thumbnail_path = os.path.join(output_path, f"{filename}_thumbnail.jpg")

        # Check if output file already exists
        if os.path.exists(output_audio_path):
            logger.warning(f"Output file already exists: {output_audio_path}. Overwriting...")

        # Step 1: Extract thumbnail
        logger.info(f"Extracting thumbnail for: {video_path}")
        (
            ffmpeg
            .input(video_path, ss=1)  # Extract frame at 1 second
            .output(thumbnail_path, vframes=1)
            .overwrite_output()
            .run(capture_stdout=True, capture_stderr=True)
        )
        logger.info(f"Thumbnail saved to: {thumbnail_path}")

        # Step 2: Convert video to audio with metadata
        logger.info(f"Converting video to audio with metadata: {output_audio_path}")
        (
            ffmpeg
            .input(video_path)
            .output(
                output_audio_path,
                format=output_format,
                acodec="libmp3lame" if output_format == "mp3" else None,
                map_metadata=0,  # Copy metadata from input
                vn=None,          # Exclude video stream
            )
            .overwrite_output()
            .run(capture_stdout=True, capture_stderr=True)
        )
        logger.info(f"Audio converted and saved to: {output_audio_path}")

        # Step 3: Embed thumbnail using mutagen
        logger.info(f"Embedding thumbnail into: {output_audio_path} using mutagen")
        success = embed_thumbnail_mutagen(output_audio_path, thumbnail_path)
        if success:
            logger.info(f"Thumbnail embedded successfully into: {output_audio_path}")
        else:
            logger.error(f"Failed to embed thumbnail into: {output_audio_path}")

        # Optionally, remove the thumbnail image
        if os.path.exists(thumbnail_path):
            os.remove(thumbnail_path)
            logger.info(f"Removed temporary thumbnail file: {thumbnail_path}")

        return output_audio_path

    except ffmpeg.Error as e:
        logger.error(f"FFmpeg error: {e.stderr.decode()}")
        return None
    except Exception as e:
        logger.exception(f"Error converting video to audio: {e}")
        return None

if __name__ == "__main__":
    video_folder = "./tmp/youtube/videos"

    if not os.path.exists(video_folder):
        logger.error(f"Video folder does not exist: {video_folder}")
    else:
        with ProcessPoolExecutor(max_workers=12) as executor:
            futures = [
                executor.submit(
                    convert_video_to_audio, os.path.join(video_folder, video_file)
                )
                for video_file in os.listdir(video_folder)
                if video_file.endswith((".mp4", ".mkv", ".avi"))
            ]
            for future in as_completed(futures):
                result = future.result()
                if result:
                    logger.info(f"Converted: {result}")
