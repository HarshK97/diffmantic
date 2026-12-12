# Fetch user account from the v2 endpoint.
def fetch_user(user_id):
    url = "https://api.example.com/v2/accounts/" + str(user_id)
    return http_get(url)
