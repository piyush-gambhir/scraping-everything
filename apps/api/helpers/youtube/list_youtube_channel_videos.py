try:
    from googleapiclient.discovery import build
except Exception as e:  # pragma: no cover - optional dep
    raise ImportError(
        "google-api-python-client is required for this helper. Install with 'pip install google-api-python-client'"
    ) from e
from utils.logger import setup_logger

logger = setup_logger(__name__)


def list_youtube_videos_google_api(channel_id, api_key):
    logger.info("Starting to list YouTube videos for channel ID: %s", channel_id)

    try:
        youtube = build("youtube", "v3", developerKey=api_key)
        logger.debug("YouTube API client initialized successfully.")

        channel_response = (
            youtube.channels().list(part="contentDetails", id=channel_id).execute()
        )
        logger.debug("Channel response received: %s", channel_response)

        if "items" not in channel_response or len(channel_response["items"]) == 0:
            logger.warning("Invalid channel ID or no data found.")
            return

        uploads_playlist_id = channel_response["items"][0]["contentDetails"][
            "relatedPlaylists"
        ]["uploads"]
        logger.info("Uploads playlist ID found: %s", uploads_playlist_id)

        videos = []
        next_page_token = None
        while True:
            playlist_response = (
                youtube.playlistItems()
                .list(
                    part="snippet",
                    playlistId=uploads_playlist_id,
                    maxResults=50,
                    pageToken=next_page_token,
                )
                .execute()
            )
            logger.debug(
                "Playlist response received with page token: %s", next_page_token
            )

            for item in playlist_response["items"]:
                video_title = item["snippet"]["title"]
                video_id = item["snippet"]["resourceId"]["videoId"]
                video_url = f"https://www.youtube.com/watch?v={video_id}"
                videos.append((video_title, video_url))
                logger.debug("Added video - Title: %s, URL: %s", video_title, video_url)

            next_page_token = playlist_response.get("nextPageToken")
            if not next_page_token:
                logger.debug("No more pages to retrieve.")
                break

        for title, link in videos:
            print(f"{title}: {link}")
        logger.info(
            "Successfully listed %d videos for channel ID: %s", len(videos), channel_id
        )

    except Exception as e:
        logger.error("An error occurred: %s", e)


# Replace with your YouTube Data API key and channel ID
API_KEY = "YOUR_YOUTUBE_DATA_API_KEY"
CHANNEL_ID = "YOUR_CHANNEL_ID"

list_youtube_videos_google_api(CHANNEL_ID, API_KEY)
