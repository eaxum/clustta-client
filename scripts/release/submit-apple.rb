#!/usr/bin/env ruby

require "base64"
require "json"
require "net/http"
require "openssl"
require "uri"

API_URL = "https://api.appstoreconnect.apple.com"
PROCESSING_TIMEOUT_SECONDS = 1_800
POLL_INTERVAL_SECONDS = 30

def required_environment(name)
  value = ENV[name]
  abort "#{name} is required" if value.nil? || value.empty?
  value
end

def base64url(value)
  Base64.urlsafe_encode64(value, padding: false)
end

def jwt_token(key_id, issuer_id, private_key_path)
  header = base64url({ alg: "ES256", kid: key_id, typ: "JWT" }.to_json)
  payload = base64url({ iss: issuer_id, iat: Time.now.to_i, exp: Time.now.to_i + 1_200, aud: "appstoreconnect-v1" }.to_json)
  signing_input = "#{header}.#{payload}"
  key = OpenSSL::PKey::EC.new(File.read(private_key_path))
  signature = OpenSSL::ASN1.decode(key.dsa_sign_asn1(OpenSSL::Digest::SHA256.digest(signing_input)))
  raw_signature = signature.value.map { |integer| integer.value.to_s(2).rjust(32, "\0") }.join
  "#{signing_input}.#{base64url(raw_signature)}"
end

def request(token, method, path, body = nil, query = nil)
  uri = URI.join(API_URL, path)
  uri.query = URI.encode_www_form(query) if query
  request_class = {
    get: Net::HTTP::Get,
    post: Net::HTTP::Post,
    patch: Net::HTTP::Patch,
  }.fetch(method)
  http_request = request_class.new(uri)
  http_request["Authorization"] = "Bearer #{token}"
  http_request["Content-Type"] = "application/json"
  http_request.body = JSON.generate(body) if body
  response = Net::HTTP.start(uri.hostname, uri.port, use_ssl: true) { |http| http.request(http_request) }
  parsed = response.body.empty? ? {} : JSON.parse(response.body)
  unless response.is_a?(Net::HTTPSuccess)
    abort "App Store Connect #{method.to_s.upcase} #{path} failed (#{response.code}): #{response.body}"
  end
  parsed
end

def find_or_create_version(token, app_id, version)
  response = request(token, :get, "/v1/appStoreVersions", nil, {
    "filter[app]" => app_id,
    "filter[platform]" => "MAC_OS",
    "filter[versionString]" => version,
  })
  return response.fetch("data").first unless response.fetch("data").empty?

  request(token, :post, "/v1/appStoreVersions", {
    data: {
      type: "appStoreVersions",
      attributes: { platform: "MAC_OS", versionString: version },
      relationships: { app: { data: { type: "apps", id: app_id } } },
    },
  }).fetch("data")
end

def update_localization(token, version_id, whats_new)
  response = request(token, :get, "/v1/appStoreVersionLocalizations", nil, {
    "filter[appStoreVersion]" => version_id,
    "filter[locale]" => "en-US",
  })
  localization = response.fetch("data").first
  if localization
    request(token, :patch, "/v1/appStoreVersionLocalizations/#{localization.fetch("id")}", {
      data: { type: "appStoreVersionLocalizations", id: localization.fetch("id"), attributes: { whatsNew: whats_new } },
    })
    return
  end

  request(token, :post, "/v1/appStoreVersionLocalizations", {
    data: {
      type: "appStoreVersionLocalizations",
      attributes: { locale: "en-US", whatsNew: whats_new },
      relationships: { appStoreVersion: { data: { type: "appStoreVersions", id: version_id } } },
    },
  })
end

def wait_for_build(token, app_id, build_number)
  deadline = Time.now + PROCESSING_TIMEOUT_SECONDS
  loop do
    response = request(token, :get, "/v1/builds", nil, {
      "filter[app]" => app_id,
      "filter[version]" => build_number,
      "limit" => "1",
    })
    build = response.fetch("data").first
    return build if build && build.dig("attributes", "processingState") == "VALID"
    abort "App Store Connect build processing timed out" if Time.now >= deadline
    sleep POLL_INTERVAL_SECONDS
  end
end

key_id = required_environment("APPLE_API_KEY_ID")
issuer_id = required_environment("APPLE_API_ISSUER_ID")
app_id = required_environment("APPLE_APP_ID")
private_key_path = required_environment("APPLE_API_PRIVATE_KEY_PATH")
submission_mode = ENV.fetch("APPLE_SUBMISSION_MODE", "submit")
unless %w[validate prepare submit].include?(submission_mode)
  abort "Unsupported Apple submission mode: #{submission_mode}"
end
token = jwt_token(key_id, issuer_id, private_key_path)

if submission_mode == "validate"
  request(token, :get, "/v1/apps/#{app_id}")
  puts "Validated App Store Connect access for app #{app_id}."
  exit
end

version = required_environment("VERSION")
build_number = required_environment("APPLE_BUILD_NUMBER")
whats_new = required_environment("APPLE_RELEASE_NOTES")
app_store_version = find_or_create_version(token, app_id, version)
version_id = app_store_version.fetch("id")
update_localization(token, version_id, whats_new)
build = wait_for_build(token, app_id, build_number)
request(token, :patch, "/v1/appStoreVersions/#{version_id}/relationships/build", {
  data: { type: "builds", id: build.fetch("id") },
})
if submission_mode == "prepare"
  puts "Prepared Clustta #{version} build #{build_number} without submitting it to App Review."
  exit
end

request(token, :post, "/v1/appStoreVersionSubmissions", {
  data: {
    type: "appStoreVersionSubmissions",
    relationships: { appStoreVersion: { data: { type: "appStoreVersions", id: version_id } } },
  },
})
puts "Submitted Clustta #{version} build #{build_number} to App Review."
