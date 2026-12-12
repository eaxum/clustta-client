#!/usr/bin/env bash
set -euo pipefail

: "${VERSION:?VERSION is required}"
: "${CANNY_API_KEY:?CANNY_API_KEY is required}"
: "${DISCORD_WEBHOOK_URL:?DISCORD_WEBHOOK_URL is required}"
: "${X_CLIENT_ID:?X_CLIENT_ID is required}"
: "${X_CLIENT_SECRET:?X_CLIENT_SECRET is required}"
: "${X_REFRESH_TOKEN:?X_REFRESH_TOKEN is required}"
: "${X_SECRET_ROTATION_TOKEN:?X_SECRET_ROTATION_TOKEN is required}"

announcement_mode=${ANNOUNCEMENT_MODE:-production}
state_file=${ANNOUNCEMENT_STATE_FILE:-release-announcement-state.json}
case "$announcement_mode" in
  production)
    announcement_prefix=""
    ;;
  rehearsal)
    announcement_prefix="[RELEASE AUTOMATION TEST] "
    ;;
  *)
    echo "Unsupported announcement mode: $announcement_mode" >&2
    exit 1
    ;;
esac

if ! gh release download "v${VERSION}" --pattern "$state_file" --clobber; then
  printf '{}\n' > "$state_file"
fi

title="${announcement_prefix}$(jq -r '.canny.title' announcement.json)"
details="${announcement_prefix}$(jq -r '.canny.body' announcement.json)"
entry_id=$(jq -r '.cannyEntryId // empty' "$state_file")
if [ -z "$entry_id" ]; then
  entries=$(curl --fail --silent --show-error https://canny.io/api/v1/entries/list \
    --data-urlencode "apiKey=${CANNY_API_KEY}" --data-urlencode 'limit=10000')
  entry_id=$(jq -r --arg title "$title" '.entries[] | select(.title == $title) | .id' <<< "$entries" | head -n 1)
fi
if [ -z "$entry_id" ]; then
  entry_id=$(curl --fail --silent --show-error https://canny.io/api/v1/entries/create \
    --data-urlencode "apiKey=${CANNY_API_KEY}" \
    --data-urlencode "title=${title}" \
    --data-urlencode "details=${details}" \
    --data-urlencode "type=$(jq -r '.canny.types[0]' announcement.json)" | jq -r '.id')
fi
canny_update=$(jq -n \
  --arg apiKey "$CANNY_API_KEY" \
  --arg entryID "$entry_id" \
  --arg title "$title" \
  --arg details "$details" \
  --argjson types "$(jq '.canny.types' announcement.json)" \
  '{apiKey: $apiKey, entryID: $entryID, title: $title, details: $details, types: $types}')
curl --fail --silent --show-error https://canny.io/api/v1/entries/update \
  -H 'Content-Type: application/json' --data "$canny_update" >/dev/null
curl --fail --silent --show-error https://canny.io/api/v1/entries/change_status \
  --data-urlencode "apiKey=${CANNY_API_KEY}" \
  --data-urlencode "entryID=${entry_id}" \
  --data-urlencode 'status=published' >/dev/null
jq --arg id "$entry_id" '.cannyEntryId = $id' "$state_file" > "$state_file.tmp"
mv "$state_file.tmp" "$state_file"

discord_content="${announcement_prefix}$(jq -r '.social.discord' announcement.json)"
discord_message=$(jq -n --arg content "$discord_content" '{content: $content}')
discord_message_id=$(jq -r '.discordMessageId // empty' "$state_file")
if [ -n "$discord_message_id" ]; then
  curl --fail --silent --show-error -X PATCH \
    "${DISCORD_WEBHOOK_URL}/messages/${discord_message_id}" \
    -H 'Content-Type: application/json' --data "$discord_message" >/dev/null
else
  discord_message_id=$(curl --fail --silent --show-error \
    "${DISCORD_WEBHOOK_URL}?wait=true" \
    -H 'Content-Type: application/json' --data "$discord_message" | jq -r '.id')
  jq --arg id "$discord_message_id" '.discordMessageId = $id' "$state_file" > "$state_file.tmp"
  mv "$state_file.tmp" "$state_file"
fi

x_post_id=$(jq -r '.xPostId // empty' "$state_file")
if [ -z "$x_post_id" ]; then
  token_response=$(curl --fail --silent --show-error https://api.x.com/2/oauth2/token \
    --user "${X_CLIENT_ID}:${X_CLIENT_SECRET}" \
    --data-urlencode 'grant_type=refresh_token' \
    --data-urlencode "refresh_token=${X_REFRESH_TOKEN}")
  access_token=$(jq -r '.access_token' <<< "$token_response")
  next_refresh_token=$(jq -r '.refresh_token // empty' <<< "$token_response")
  if [ -n "$next_refresh_token" ] && [ "$next_refresh_token" != "$X_REFRESH_TOKEN" ]; then
    printf '%s' "$next_refresh_token" | GH_TOKEN="$X_SECRET_ROTATION_TOKEN" gh secret set \
      X_REFRESH_TOKEN --env release-announcements --repo "$GITHUB_REPOSITORY"
  fi
  x_text="${announcement_prefix}$(jq -r '.social.x' announcement.json)"
  if [ "$(jq -rn --arg text "$x_text" '$text | length')" -gt 280 ]; then
    echo "X announcement exceeds 280 characters" >&2
    exit 1
  fi
  x_post=$(jq -n --arg text "$x_text" '{text: $text}')
  x_post_id=$(curl --fail --silent --show-error https://api.x.com/2/tweets \
    -H "Authorization: Bearer ${access_token}" \
    -H 'Content-Type: application/json' --data "$x_post" | jq -r '.data.id')
  jq --arg id "$x_post_id" '.xPostId = $id' "$state_file" > "$state_file.tmp"
  mv "$state_file.tmp" "$state_file"
fi

gh release upload "v${VERSION}" "$state_file" --clobber
