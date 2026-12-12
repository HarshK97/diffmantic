# Fetch user profile from the v1 endpoint.
def fetch_user(user_id):
    url = "https://api.example.com/v1/users/" + str(user_id)
    return http_get(url)
