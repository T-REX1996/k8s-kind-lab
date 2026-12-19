require "sinatra"
require "redis"
require "securerandom"
require "json"

set :bind, "0.0.0.0"
set :port, 4567

REDIS = Redis.new(
  host: ENV.fetch("REDIS_HOST", "redis"),
  password: ENV["REDIS_PASSWORD"]
)

before { content_type :json }

post "/jobs" do
  text = request.body.read.to_s
  halt 400, { error: "text is empty" }.to_json if text.strip.empty?

  id = SecureRandom.hex(4)
  REDIS.hset("job:#{id}", "status", "queued", "text", text)
  REDIS.lpush("jobs", id)
  status 202
  { id: id }.to_json
end

get "/jobs/:id" do
  job = REDIS.hgetall("job:#{params[:id]}")
  halt 404, { error: "not found" }.to_json if job.empty?

  { id: params[:id], status: job["status"], result: job["result"] }.to_json
end

get "/healthz" do
  REDIS.ping
  { status: "ok" }.to_json
end
